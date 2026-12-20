/*
Copyright 2018 Google LLC

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package integration

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	ggcrtypes "github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/osscontainertools/kaniko/pkg/provenance"
	"github.com/osscontainertools/kaniko/pkg/tracing"
	"github.com/osscontainertools/kaniko/pkg/util"
)

const (
	// ExecutorImage is the name of the kaniko executor image
	ExecutorImage = "executor-image"
	// WarmerImage is the name of the kaniko cache warmer image
	WarmerImage = "warmer-image"

	dockerPrefix     = "docker-"
	kanikoPrefix     = "kaniko-"
	buildContextPath = "/workspace"
	cacheDir         = "/workspace/cache"
	baseImageToCache = "debian:13.7@sha256:4c25275446ca371766b8b093c696782eabce06263fccacb8d5d813b3dc44b308"

	ExecutorImageMoved       = "executor-image-moved"
	ExecutorImageTainted     = "executor-image-tainted"
	ExecutorImageBakeContext = "executor-image-bake-context"
	ExecutorImageWarmed      = "executor-image-warmed"
	AlpineImage              = "alpine-image"
)

var coverageDir string

func addCoverageFlags(flags []string) []string {
	if coverageDir == "" {
		return flags
	}
	return append(flags, "-v", coverageDir+":/covdata", "-e", "GOCOVERDIR=/covdata")
}

// addKanikoEnvFlags passes the suite's feature-flag matrix (KanikoEnv) to the executor
// container. Every executor invocation must use it so all tests exercise the same flags.
func addKanikoEnvFlags(flags []string, buildID string) []string {
	token := mintIdentityToken()
	if token != "" {
		// a failing build logs the command line, so the token travels in the environment
		os.Setenv(tracing.IDTokenEnv, token)
	}
	identity := os.Getenv(tracing.IDTokenEnv) != ""
	for _, envVariable := range KanikoEnv {
		// an executor asked to log in without an identity warns, which fails the build
		if envVariable == tracing.TokenExchangeEndpointEnv && !identity {
			continue
		}
		flags = append(flags, "-e", envVariable)
	}
	return append(flags, "-e", tracing.BuildIDEnv+"="+buildID)
}

const (
	githubRequestURLEnv   = "ACTIONS_ID_TOKEN_REQUEST_URL"
	githubRequestTokenEnv = "ACTIONS_ID_TOKEN_REQUEST_TOKEN"
	telemetryAudience     = "kaniko-telemetry"
	mintTimeout           = 10 * time.Second
)

// mintIdentityToken returns the token one build logs in with. GitHub's expires five
// minutes on, a fraction of a suite, so each build gets its own. A pull request from a
// fork is not granted id-token: write and has none, and the request token stays on the
// host because a RUN step can read the executor's environment.
func mintIdentityToken() string {
	requestURL := os.Getenv(githubRequestURLEnv)
	requestToken := os.Getenv(githubRequestTokenEnv)
	if requestURL == "" || requestToken == "" {
		return ""
	}
	token, err := mintIDToken(requestURL, requestToken)
	if err != nil {
		fmt.Fprintf(os.Stderr, "minting an identity token failed: %v\n", err)
		return ""
	}
	return token
}

// the request URL already carries a query string, so the audience appends
func mintIDToken(requestURL, requestToken string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mintTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL+"&audience="+telemetryAudience, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+requestToken)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", requestURL, resp.Status)
	}
	var minted struct {
		Value string `json:"value"`
	}
	err = json.NewDecoder(resp.Body).Decode(&minted)
	if err != nil {
		return "", err
	}
	if minted.Value == "" {
		return "", fmt.Errorf("%s: returned no token", requestURL)
	}
	return minted.Value, nil
}

// Arguments to build Dockerfiles with, used for both docker and kaniko builds
var argsMap = map[string][]string{
	"Dockerfile_test_run":             {"file=/file"},
	"Dockerfile_test_run_new":         {"file=/file"},
	"Dockerfile_test_run_redo":        {"file=/file"},
	"Dockerfile_test_workdir":         {"workdir=/arg/workdir"},
	"Dockerfile_test_add":             {"file=context/foo"},
	"Dockerfile_test_arg_secret":      {"SSH_PRIVATE_KEY", "SSH_PUBLIC_KEY=Pµbl1cK€Y"},
	"Dockerfile_test_run_secret_hint": {"PASSWORD=01234567" + "89ABCDEF"},
	"Dockerfile_test_onbuild":         {"file=/tmp/onbuild"},
	"Dockerfile_test_scratch": {
		"image=scratch",
		"hello=hello-value",
		"file=context/foo",
		"file3=context/b*",
	},
	"Dockerfile_test_multistage":   {"file=/foo2"},
	"Dockerfile_test_issue_mz655":  {"BASE_TAG=1.38.0"},
	"Dockerfile_test_issue_3373":   {"DIGEST=sha256:a680e90a30faae7b193edf63b088a11edf856f731d93c25f1fd7c1a21cf82d06"},
	"Dockerfile_test_issue_mz1378": {"TAG=13.7"},
	"Dockerfile_test_issue_mz1375": {
		"URL=https://github.com/GoogleCloudPlatform/docker-credential-gcr/releases/download/v1.4.3/docker-credential-gcr_linux_386-1.4.3.tar.gz",
		"SHA=sha256:a680e90a30faae7b193edf63b088a11edf856f731d93c25f1fd7c1a21cf82d06",
	},
	"Dockerfile_test_issue_mz1375_arg_fail":       {"URL=https://github.com/GoogleCloudPlatform/docker-credential-gcr/releases/download/v1.4.3/docker-credential-gcr_linux_386-1.4.3.tar.gz"},
	"Dockerfile_test_issue_mz1375_empty_arg_fail": {"SHA="},
	"Dockerfile_test_issue_mz1539":                {`BASE="debian:13.7"`},
	"Dockerfile_test_issue_mz1548":                {"UNSET_ARG", "EMPTY_ENV_ARG", "SET_ENV_ARG", "EXPLICIT_EMPTY="},
	"Dockerfile_test_issue_mz1561":                {"BASE=", "REF=tag=busybox:1.38", "UNDECLARED=missing", "LATE=missing", "TARGETARCH=early-arch"},
}

var argsMapVersion1 = map[string][]string{
	"Dockerfile_test_issue_mz655":      {"BASE_TAG=1.37.0"},
	"Dockerfile_test_issue_mz876_del":  {"V=1"},
	"Dockerfile_test_issue_mz876_link": {"V=1"},
}

// Environment to build Dockerfiles with, used for both docker and kaniko builds
var envsMap = map[string][]string{
	"Dockerfile_test_arg_secret":   {"SSH_PRIVATE_KEY=ThEPriv4t3Key"},
	"Dockerfile_test_issue_519":    {"DOCKER_BUILDKIT=0"},
	"Dockerfile_test_issue_cg188":  {"SECRET=blubb"},
	"Dockerfile_test_issue_mz1336": {"SECRET=blubb"},
	"Dockerfile_test_issue_mz1548": {"EMPTY_ENV_ARG=", "SET_ENV_ARG=from_env"},
	"Dockerfile_test_issue_mz1679": {tracing.EndpointEnv + "=file:///dev/stdout"},
	"Dockerfile_test_issue_mz334":  {"FF_KANIKO_SKIP_CACHED_STAGES=1"},
	"Dockerfile_test_issue_mz960":  {"FF_KANIKO_SKIP_CACHED_STAGES=1"},
	"Dockerfile_test_issue_mz473":  {"KANIKO_DIR=/kaniko2"},
	"Dockerfile_test_issue_mz661":  {"KANIKO_DIR=/kaniko2"},
	"Dockerfile_test_issue_mz1065": {"KANIKO_DIR=/tmpdir/kaniko2"},
	// mz970: layout layers carry no reference, so a stored base cannot be mounted
	"Dockerfile_test_issue_mz1007":   {"FF_KANIKO_SHARED_BASE_CACHE=0"},
	"Dockerfile_test_issue_mz991":    {"FF_KANIKO_MAINTAINER=0"},
	"Dockerfile_test_stopsignal":     {"FF_KANIKO_OCI_SCRATCH_BASE=0"},
	"Dockerfile_test_healthcheck":    {"FF_KANIKO_OCI_SCRATCH_BASE=0"},
	"Dockerfile_test_issue_mz1805":   {"FF_KANIKO_OCI_SCRATCH_BASE=0"},
	"Dockerfile_test_issue_mz1133_1": {"FF_KANIKO_COPY_AS_ROOT=0"},
	"Dockerfile_test_issue_mz1173":   {"FF_KANIKO_COPY_AS_ROOT=0"},
	// mz1565: volumes only reach the ignore list without FF_KANIKO_SNAPSHOT_VOLUMES
	"Dockerfile_test_issue_mz1565_volume":                {"FF_KANIKO_SNAPSHOT_VOLUMES=0"},
	"Dockerfile_test_issue_cg574":                        {"FF_KANIKO_SNAPSHOT_VOLUMES=0"},
	"Dockerfile_test_issue_mz1702":                       {"FF_KANIKO_SNAPSHOT_VOLUMES=0"},
	"Dockerfile_test_issue_mz1133_2":                     {"FF_KANIKO_COPY_AS_ROOT=0"},
	"Dockerfile_test_issue_mz881":                        {"KANIKO_127_0_0_2:5001_USER=kanikotest", "KANIKO_127_0_0_2:5001_PASSWORD=kanikotest"},
	"Dockerfile_test_confine_context_root_kaniko":        {"FF_KANIKO_CONFINE_CONTEXT_ROOT=0"},
	"Dockerfile_test_confine_run_secret_symlink":         {"SECRET=super-secret-value"},
	"Dockerfile_test_confine_run_secret_parent":          {"SECRET=super-secret-value"},
	"Dockerfile_test_confine_mounted_symlink_nonmount":   {"KANIKO_DIR=/opt/kaniko"},
	"Dockerfile_test_confine_trace_omit_dockerignore":    {tracing.EndpointEnv + "=file:///dev/stdout", tracing.OmitDockerfileEnv + "=true"},
	"Dockerfile_test_confine_trace_symlink_dockerignore": {tracing.EndpointEnv + "=file:///dev/stdout"},
}

var KanikoEnv = []string{
	"FF_KANIKO_ADD_CHECKSUM=1",
	"FF_KANIKO_ADD_CHOWN_TAR=1",
	"FF_KANIKO_ADD_FOLLOW_SYMLINK=1",
	"FF_KANIKO_ADD_RESOLVE_ONCE=1",
	"FF_KANIKO_ADD_UNPACK=1",
	"FF_KANIKO_ALIGN_HISTORY=1",
	"FF_KANIKO_ARG_LITERAL_NAME=1",
	"FF_KANIKO_BAKE_DEFAULT_LAST_STAGE=1",
	"FF_KANIKO_BAKE_RESET_VOLUMES=1",
	"FF_KANIKO_CACHE_ADD_SOURCES=1",
	"FF_KANIKO_CACHE_COPY_FROM=1",
	"FF_KANIKO_CACHE_HASH_BLAKE3=1",
	"FF_KANIKO_CACHE_IMAGE_INDEX=1",
	"FF_KANIKO_CACHE_LOOKAHEAD=1",
	"FF_KANIKO_CHOWN_ON_IMPLICIT_DIRS=1",
	"FF_KANIKO_CONFINE_CONTEXT_ROOT=1",
	"FF_KANIKO_CONFINE_COPY_DEST=1",
	"FF_KANIKO_CONFINE_GIT_DIR=1",
	"FF_KANIKO_CONFINE_RUN_MOUNT_TARGET=1",
	"FF_KANIKO_COPY_AS_ROOT=1",
	"FF_KANIKO_COPY_CHMOD_ON_IMPLICIT_DIRS=1",
	"FF_KANIKO_COPY_EXCLUDE=1",
	"FF_KANIKO_COPY_FOLLOW_SYMLINK=1",
	"FF_KANIKO_COPY_FROM_SKIP_DOCKERIGNORE=1",
	"FF_KANIKO_COPY_KEEP_DEST_OWNER=1",
	"FF_KANIKO_COPY_LINK=1",
	"FF_KANIKO_COPY_PARENTS=1",
	"FF_KANIKO_COPY_SKIP_SPECIAL_FILES=1",
	"FF_KANIKO_COPY_SUBDIR_MODE=1",
	"FF_KANIKO_COPY_SYMLINK_OWNER=1",
	"FF_KANIKO_CROSS_REPO_MOUNT=1",
	"FF_KANIKO_DEFER_CACHE_PUSH=1",
	"FF_KANIKO_DEPRECATE_LAYERLESS_CACHE_ENTRIES=1",
	"FF_KANIKO_DOCKERFILE_UNSET=1",
	"FF_KANIKO_ENV_OVERRIDE_ARG=1",
	"FF_KANIKO_EXPAND_HEREDOC=1",
	"FF_KANIKO_EXTRACT_FIFOS=1",
	"FF_KANIKO_FAST_SECUREJOIN=1",
	"FF_KANIKO_FORMAT_INDEPENDENT_CACHE_KEY=1",
	"FF_KANIKO_FROM_LEX_ONCE=1",
	"FF_KANIKO_FROM_PLATFORM=1",
	"FF_KANIKO_FROM_PREDEFINED_ARGS=1",
	"FF_KANIKO_FROM_RESET=1",
	"FF_KANIKO_GLOB_CHAR_PATHS=1",
	"FF_KANIKO_GLOBAL_BUILD_ARGS=1",
	"FF_KANIKO_HASH_DIR_FRAMING=1",
	"FF_KANIKO_IGNORE_CACHE_DIR=1",
	"FF_KANIKO_IMAGE_STAGES=1",
	"FF_KANIKO_INFER_CROSS_STAGE_CACHE_KEY=1",
	"FF_KANIKO_INHERIT_COMPRESSION=1",
	"FF_KANIKO_ISOLATE_CACHE_PUSH=1",
	"FF_KANIKO_LAYER_HINTS=1",
	"FF_KANIKO_LITERAL_PATH_PREFIX=1",
	"FF_KANIKO_LOCAL_CONTEXT_SUB_PATH=1",
	"FF_KANIKO_LOCAL_UNPACK_REQUIRES_TAR=1",
	"FF_KANIKO_MAINTAINER=1",
	"FF_KANIKO_NATIVE_COPY=1",
	"FF_KANIKO_NATIVE_INIT=1",
	"FF_KANIKO_NEW_RUN_DELETES=1",
	"FF_KANIKO_OCI_SCRATCH_BASE=1",
	"FF_KANIKO_PARALLEL_GUNZIP=1",
	"FF_KANIKO_PARALLEL_HASH=1",
	"FF_KANIKO_PATH_SCOPED_REGISTRY_AUTH=1",
	"FF_KANIKO_PEEK_ARCHIVE_HEADER=1",
	"FF_KANIKO_PLATFORM_CACHE_KEY=1",
	"FF_KANIKO_POOL_REGISTRY_CONNECTIONS=1",
	"FF_KANIKO_PRECOMPILE_DOCKERIGNORE=1",
	"FF_KANIKO_PRESERVE_MOUNTED_SYMLINKS=1",
	"FF_KANIKO_PROBE_CREDENTIALS=1",
	"FF_KANIKO_REGISTRY_MAP_PATH_PREFIX=1",
	"FF_KANIKO_REJECT_FORWARD_STAGE_REFS=1",
	"FF_KANIKO_REPRODUCIBLE_PRESERVE_BASE_LAYERS=1",
	"FF_KANIKO_REPRODUCIBLE_PRESERVE_FORMAT=1",
	"FF_KANIKO_REPRODUCIBLE_SKIP_BASE_REWRITE=1",
	"FF_KANIKO_REPRODUCIBLE_STREAM=1",
	"FF_KANIKO_RESOLVE_CACHE_KEY=1",
	"FF_KANIKO_RESUME_BLOB_DOWNLOADS=1",
	"FF_KANIKO_REUSE_SNAPSHOT_LAYER=1",
	"FF_KANIKO_ROLLING_CACHE_KEY=1",
	"FF_KANIKO_RUN_CROSS_STAGE_BIND_MOUNT=1",
	"FF_KANIKO_RUN_HEREDOC_SCRIPT=1",
	"FF_KANIKO_RUN_HONOR_GROUP=1",
	"FF_KANIKO_RUN_MOUNT_BIND_RELATIVE=1",
	"FF_KANIKO_RUN_MOUNT_BIND_RESOLVE_SYMLINK=1",
	"FF_KANIKO_RUN_MOUNT_TMPFS=1",
	"FF_KANIKO_RUN_NETWORK_NONE=1",
	"FF_KANIKO_SCOPED_DOCKERIGNORE=1",
	"FF_KANIKO_SHALLOW_SUBMODULES=1",
	"FF_KANIKO_SHARED_BASE_CACHE=1",
	"FF_KANIKO_SHARED_LAYER_CACHE=1",
	"FF_KANIKO_SKIP_CACHED_SOURCES=1",
	"FF_KANIKO_SKIP_RELABEL_RECOMPRESS=1",
	"FF_KANIKO_SKIP_UNREAD_LAYER_CACHE=1",
	"FF_KANIKO_SKIP_UNREAD_SNAPSHOTS=1",
	"FF_KANIKO_SKIP_UNSET_BUILD_ARGS=1",
	"FF_KANIKO_SKIP_WRITE_WHITEOUTS=1",
	"FF_KANIKO_SNAPSHOT_FILE_STATE=1",
	"FF_KANIKO_SNAPSHOT_SKIP_LINK_TARGETS=1",
	"FF_KANIKO_SNAPSHOT_TRACK_CACHED_LAYERS=1",
	"FF_KANIKO_SNAPSHOT_VOLUMES=1",
	"FF_KANIKO_STAGE_SKIP_MOUNTS=1",
	"FF_KANIKO_STRICT_WHITEOUTS=1",
	"FF_KANIKO_TAR_IMPLICIT_DIR_MODE=1",
	"FF_KANIKO_UNESCAPE_MOUNT_PATHS=1",
	"FF_KANIKO_UNPACK_XZ=1",
	"FF_KANIKO_UNPACK_ZSTD=1",
	"FF_KANIKO_UNTAR_SKIP_ROOT=1",
	"FF_KANIKO_USER_DEFAULT_ROOT_GROUP=1",
	"FF_KANIKO_VERIFY_LAYER_DIGEST=1",
	"FF_KANIKO_WARMER_BUILD_ARGS=1",
	"FF_KANIKO_WARMER_EXECUTOR_PARITY=1",
	"FF_KANIKO_WARMER_FAIL_ON_ERROR=1",
	"FF_KANIKO_WARMER_PREDEFINED_ARGS=1",
	"KANIKO_PRINT_PLAN=1",
	"GORACE=halt_on_error=1",
	"KANIKO_TELEMETRY_ENDPOINT",
	"KANIKO_TELEMETRY_TOKEN_EXCHANGE_ENDPOINT",
	"KANIKO_TELEMETRY_ID_TOKEN",
	"GITHUB_ACTIONS",
	"GITHUB_REPOSITORY",
	"GITHUB_SERVER_URL",
	"GITHUB_RUN_ID",
	"GITHUB_RUN_ATTEMPT",
	"GITHUB_SHA",
	"GITHUB_HEAD_REF",
	"GITHUB_REF_NAME",
	"GITHUB_WORKFLOW",
	"GITHUB_WORKFLOW_REF",
	"GITHUB_JOB",
}

var WarmerEnv = []string{
	"FF_KANIKO_BAKE_DEFAULT_LAST_STAGE=1",
	"FF_KANIKO_CACHE_ADD_SOURCES=1",
	"FF_KANIKO_CACHE_COPY_FROM=1",
	"FF_KANIKO_CACHE_IMAGE_INDEX=1",
	"FF_KANIKO_FROM_PLATFORM=1",
	"FF_KANIKO_FROM_PREDEFINED_ARGS=1",
	"FF_KANIKO_FROM_RESET=1",
	"FF_KANIKO_RUN_CROSS_STAGE_BIND_MOUNT=1",
	"FF_KANIKO_WARMER_EXECUTOR_PARITY=1",
	"FF_KANIKO_WARMER_FAIL_ON_ERROR=1",
}

// For these images kaniko emits dockerv2, so the oracle has to emit dockerv2 too.
// oci-mediatypes=false pins the manifest format.
var dockerV2Flags = []string{"--output=type=image,oci-mediatypes=false"}

// Arguments to build Dockerfiles with when building with docker
var additionalDockerFlagsMap = map[string][]string{
	"Dockerfile_test_target":               {"--target=second"},
	"Dockerfile_test_issue_mz1805":         {"--platform=linux/arm64", "--target=output", "--output=type=image,oci-mediatypes=false"},
	"Dockerfile_test_issue_mz1562":         {"--target=expected"},
	"Dockerfile_test_issue_cg188":          {"--secret=id=netrc,env=SECRET"},
	"Dockerfile_test_issue_mz511":          {"--secret=id=netrc,src=context/foo"},
	"Dockerfile_test_issue_mz1336":         {"--secret=id=foo,env=SECRET"},
	"Dockerfile_test_cross_compile":        {"--platform=linux/" + crossCompileArch},
	"Dockerfile_test_issue_mz1559":         {"--platform=linux/" + crossCompileArch},
	"Dockerfile_test_issue_mz1559_scratch": {"--platform=linux/" + crossCompileArch},
	"Dockerfile_test_issue_mz849":          dockerV2Flags,
	"Dockerfile_test_issue_mz849_dockerv2": dockerV2Flags,
	"Dockerfile_test_issue_mz1066_docker":  dockerV2Flags,
	"Dockerfile_test_stopsignal":           dockerV2Flags,
	"Dockerfile_test_healthcheck":          dockerV2Flags,
	"Dockerfile_test_replaced_hardlinks":   dockerV2Flags,
	"Dockerfile_test_copy_root_multistage": dockerV2Flags,
	"Dockerfile_test_issue_1837":           dockerV2Flags,
	"Dockerfile_test_copy_reproducible":    dockerV2Flags,
	"Dockerfile_test_cache_copy_oci":       dockerV2Flags,
	"Dockerfile_test_add_dest_symlink_dir": dockerV2Flags,
	"issue-1020":                           dockerV2Flags,
	"issue-774":                            dockerV2Flags,
}

// Override which kaniko executor image to use for a specific test
var executorImages = map[string]string{
	"Dockerfile_test_issue_mz444":  ExecutorImageMoved,
	"Dockerfile_test_issue_mz455":  ExecutorImageTainted,
	"Dockerfile_test_issue_mz595":  AlpineImage,
	"Dockerfile_test_issue_mz1462": ExecutorImageWarmed,
}

// Arguments to build Dockerfiles with when building with kaniko
var additionalKanikoFlagsMap = map[string][]string{
	"Dockerfile_test_issue_mz1805":               {"--custom-platform=linux/arm64", "--target=output,auxiliary"},
	"Dockerfile_test_issue_mz822":                {"--cache=true", "--cache-copy-layers=true"},
	"Dockerfile_test_digest_retry":               {"--image-fs-extract-retry=2"},
	"Dockerfile_test_issue_mz1133_cache":         {"--cache-copy-layers=true"},
	"Dockerfile_test_issue_mz1201":               {"--cache-copy-layers=true"},
	"Dockerfile_test_issue_mz824":                {"--cache=true"},
	"Dockerfile_test_issue_1646":                 {"--cache=true"},
	"Dockerfile_test_issue_mz1462":               {"--cache=true", "--no-push-cache", "--cache-dir=/plain-cache", "--image-format=oci"},
	"Dockerfile_test_issue_519":                  {"--target=final_stage,nosquash1,nosquash2"},
	"Dockerfile_test_issue_mz849":                {"--image-format=docker"},
	"Dockerfile_test_issue_mz849_dockerv2":       {"--image-format=docker"},
	"Dockerfile_test_issue_mz849_ociv1":          {"--image-format=oci"},
	"Dockerfile_test_issue_mz1066_docker":        {"--image-format=docker"},
	"Dockerfile_test_issue_mz851":                {"--image-format=oci", "--compression=zstd"},
	"Dockerfile_test_multistage_args_issue_1911": {"--target=base-custom2,nosquash1,nosquash2,nosquash3"},
	"Dockerfile_test_cmd":                        {"--target=final,nosquash"},
	"Dockerfile_test_issue_mz247":                {"--target=final,nosquash"},
	"Dockerfile_test_issue_mz1648":               {"--target=final,nosquash"},
	"Dockerfile_test_issue_mz276":                {"--target=second,nosquash"},
	"Dockerfile_test_pre_defined_build_args":     {"--target=final,nosquash"},
	"Dockerfile_test_issue_1837":                 {"--target=final,nosquash"},
	"Dockerfile_test_issue_2066":                 {"--target=b,nosquash"},
	"Dockerfile_test_issue_mz782":                {"--target=final,nosquash"},
	"Dockerfile_test_issue_mz775":                {"--compressed-caching=false", "--target=final,nosquash"},
	"Dockerfile_test_add":                        {"--single-snapshot"},
	"Dockerfile_test_issue_mz621":                {"--single-snapshot"},
	"Dockerfile_test_issue_mz991":                {"--single-snapshot", "--target=final,nosquash"},
	"Dockerfile_test_run_new":                    {"--use-new-run=true"},
	"Dockerfile_test_run_redo":                   {"--snapshot-mode=redo"},
	"Dockerfile_test_scratch":                    {"--single-snapshot"},
	"Dockerfile_test_maintainer":                 {"--single-snapshot"},
	"Dockerfile_test_target":                     {"--target=second"},
	"Dockerfile_test_issue_mz1567":               {"--target=app"},
	"Dockerfile_test_snapshotter_ignorelist":     {"--use-new-run=true", "-v=trace"},
	"Dockerfile_test_issue_mz334":                {"--cache-copy-layers=true"},
	"Dockerfile_test_issue_mz960":                {"--cache-copy-layers=true"},
	"Dockerfile_test_cache_shared_base":          {"--cache-copy-layers=true"},
	"Dockerfile_test_issue_mz876":                {"--use-new-run"},
	"Dockerfile_test_issue_mz876_add":            {"--cache-copy-layers=true", "--cache-run-layers=false", "--reproducible"},
	"Dockerfile_test_issue_mz876_del":            {"--reproducible"},
	"Dockerfile_test_issue_mz876_link":           {"--cache-copy-layers=true", "--reproducible"},
	"Dockerfile_test_issue_mz879":                {"--cache-copy-layers=true", "--use-new-run"},
	"Dockerfile_test_issue_mz896":                {"--cache-copy-layers=true", "--cache-run-layers=false"},
	"Dockerfile_test_issue_mz1647_cache":         {"--cache-copy-layers=true", "--cache-run-layers=false"},
	"Dockerfile_test_issue_mz787":                {"--cache=true"},
	"Dockerfile_test_issue_mz789":                {"--cache=true", "--target=final,nosquash"},
	"Dockerfile_test_cache":                      {"--cache-copy-layers=true"},
	"Dockerfile_test_cache_oci":                  {"--cache-copy-layers=true"},
	"Dockerfile_test_cache_install":              {"--cache-copy-layers=true"},
	"Dockerfile_test_cache_install_oci":          {"--cache-copy-layers=true"},
	"Dockerfile_test_cache_copy":                 {"--cache-copy-layers=true"},
	"Dockerfile_test_cache_copy_oci":             {"--cache-copy-layers=true"},
	"Dockerfile_test_issue_add":                  {"--cache-copy-layers=true"},
	"Dockerfile_test_issue_mz655":                {"--cache-copy-layers=true"},
	"Dockerfile_test_issue_mz873":                {"--reproducible"},
	"Dockerfile_test_issue_mz774":                {"--cache-copy-layers=true"},
	"Dockerfile_test_volume_3":                   {"--skip-unused-stages=false"},
	"Dockerfile_test_multistage":                 {"--skip-unused-stages=false"},
	"Dockerfile_test_copy_root_multistage":       {"--skip-unused-stages=false"},
	"Dockerfile_test_issue_cg188":                {"--secret=id=netrc,env=SECRET"},
	// mz511: we're using /etc/nsswitch.conf because it pre-exists
	// in the kaniko image and can therefore safely be deleted.
	"Dockerfile_test_issue_mz511":          {"--secret=id=netrc,src=/etc/nsswitch.conf", "--target=second,nosquash"},
	"Dockerfile_test_ignore_path":          {"--ignore-path=/kaniko-extra-file", "--ignore-path=/kaniko-extra-dir"},
	"Dockerfile_test_cross_compile":        {"--custom-platform=linux/" + crossCompileArch},
	"Dockerfile_test_issue_mz1559":         {"--custom-platform=linux/" + crossCompileArch},
	"Dockerfile_test_issue_mz1559_scratch": {"--custom-platform=linux/" + crossCompileArch},
	"Dockerfile_test_issue_mz529":          {"--cleanup", "--target=final,nosquash"},
	"Dockerfile_test_issue_mz595":          {"--cleanup"},
	"Dockerfile_test_issue_mz661":          {"--secret=id=kaniko,src=/kaniko/executor"},
	"Dockerfile_test_issue_mz1336":         {"--secret=id=foo,env=SECRET"},
	"Dockerfile_test_issue_mz992":          {"--dryrun", "--tar-path=/kaniko/dryrun.tar", "--oci-layout-path=/kaniko/dryrun-layout"},
	"Dockerfile_test_issue_mz881": {
		"--registry-certificate=localhost:5000=/mz881/registry-ca.crt",
		"--registry-certificate=127.0.0.2:5001=/kaniko/ssl/certs/ca-certificates.crt",
		"--destination=127.0.0.2:5001/kaniko/mz881:latest",
	},
	"Dockerfile_test_issue_mz1227":                {"--predefined-annotations"},
	"Dockerfile_test_issue_mz1227_ci":             {"--predefined-annotations"},
	"Dockerfile_test_issue_mz1227_mismatch":       {"--predefined-annotations"},
	"Dockerfile_test_issue_mz1227_reproducible":   {"--predefined-annotations", "--reproducible"},
	"Dockerfile_test_issue_mz1227_annotation":     {"--predefined-annotations", "--annotation=org.opencontainers.image.revision=override"},
	"Dockerfile_test_issue_mz1227_detached":       {"--predefined-annotations"},
	"Dockerfile_test_issue_mz1227_merged_result":  {"--predefined-annotations"},
	"Dockerfile_test_issue_mz1227_squash":         {"--predefined-annotations"},
	"Dockerfile_test_issue_mz1230":                {"--provenance", "--predefined-annotations", "--index-file=/index/index.json"},
	"Dockerfile_test_issue_mz1230_no_index":       {"--index-file=/tmp/index.json"},
	"Dockerfile_test_issue_mz1230_no_push_tar":    {"--provenance", "--no-push", "--tar-path=/tmp/image.tar", "--index-file=/tmp/index.json"},
	"Dockerfile_test_issue_mz1230_tar_no_index":   {"--provenance", "--tar-path=/tmp/image.tar"},
	"Dockerfile_test_issue_mz1230_tar":            {"--provenance", "--tar-path=/index/image.tar", "--index-file=/index/index.json"},
	"Dockerfile_test_issue_mz1230_reproducible":   {"--provenance", "--predefined-annotations", "--reproducible"},
	"Dockerfile_test_issue_mz1230_oci":            {"--provenance", "--image-format=oci", "--predefined-annotations", "--annotation=org.opencontainers.image.revision=override"},
	"Dockerfile_test_require_digest":              {"--require-digest"},
	"Dockerfile_test_require_digest_fail":         {"--require-digest"},
	"Dockerfile_test_issue_mz1375":                {"--require-add-checksum"},
	"Dockerfile_test_issue_mz1375_fail":           {"--require-add-checksum"},
	"Dockerfile_test_issue_mz1375_arg_fail":       {"--require-add-checksum"},
	"Dockerfile_test_issue_mz1375_empty_arg_fail": {"--require-add-checksum"},
	"Dockerfile_test_issue_mz1375_stage_fail":     {"--require-add-checksum"},
	"issue-mz1374": {"-c", "/workspace/../workspace"},
	"Dockerfile_test_issue_mz1469_surplus_reproducible":  {"--reproducible"},
	"Dockerfile_test_issue_mz1480":                       {"--reproducible"},
	"Dockerfile_test_issue_mz1814":                       {"--reproducible"},
	"Dockerfile_test_issue_mz1565":                       {"-c", "/ctx[1]"},
	"Dockerfile_test_issue_cg574":                        {"-c", `/vol[1]/ctx\x`},
	"Dockerfile_test_issue_mz1644":                       {"-c", "/ctx dir"},
	"Dockerfile_test_registry_map_path_prefix":           {"--registry-map=localhost:5000=localhost:5000/mirror.example.com", "--skip-default-registry-fallback"},
	"Dockerfile_test_confine_context_root_local":         {"-c", "/confine-ctx/services/api"},
	"Dockerfile_test_confine_context_root_subpath":       {"-c", "dir:///confine-ctx", "--context-sub-path", "services/api"},
	"Dockerfile_test_confine_context_root_tar_subpath":   {"-c", "tar:///confine-ctx/ctx.tar.gz", "--context-sub-path", "app"},
	"Dockerfile_test_confine_context_root_dangling":      {"-c", "/confine-ctx/services/dangling"},
	"Dockerfile_test_confine_context_root_kaniko":        {"-c", "/confine-ctx/services/kaniko"},
	"Dockerfile_test_confine_context_root_cwd_slash":     {"-c", "/confine-ctx/services/api/sub"},
	"Dockerfile_test_confine_git_ref":                    {"-c", "/confine-git", "--predefined-annotations"},
	"Dockerfile_test_confine_git_dir":                    {"-c", "/confine-git/ctx", "--predefined-annotations"},
	"Dockerfile_test_confine_run_secret_symlink":         {"--secret=id=tok,env=SECRET"},
	"Dockerfile_test_confine_run_secret_parent":          {"--secret=id=tok,env=SECRET"},
	"Dockerfile_test_confine_dockerfile_symlink":         {"-c", "/confine-df", "-f", "Dockerfile"},
	"Dockerfile_test_confine_trace_omit_dockerignore":    {"-c", "/confine-trace-omit", "-f", "/confine-trace-omit/Dockerfile"},
	"Dockerfile_test_confine_trace_symlink_dockerignore": {"-c", "/confine-trace-link", "-f", "/confine-trace-link/Dockerfile"},
	"Dockerfile_test_confine_kaniko_dir_flag":            {"--kaniko-dir=/kaniko2", "--secret=id=kaniko,src=/kaniko/executor"},
}

var expectErr = map[string]int{
	"Dockerfile_test_issue_cg326_1":  1,
	"Dockerfile_test_issue_mz1140":   1,
	"Dockerfile_test_issue_mz1564_1": 1,
	"Dockerfile_test_add_404":        1,
	"Dockerfile_test_issue_3373_1":   1,
	"Dockerfile_test_issue_3373_2":   1,
	"Dockerfile_test_issue_3373_3":   1,
	"Dockerfile_test_issue_3373_4":   1,
	"Dockerfile_test_issue_mz1160_1": 1,
	"Dockerfile_test_issue_mz1160_2": 1,
	"Dockerfile_test_issue_mz1160_3": 1,
	"Dockerfile_test_issue_mz1160_4": 1,
	"Dockerfile_test_issue_mz1764_2": 1,
	"Dockerfile_test_issue_mz1764_3": 1,
	"Dockerfile_test_issue_mz1764_4": 1,
	"Dockerfile_test_issue_mz1764_6": 1,
	"Dockerfile_test_issue_mz881":    1,
	"Dockerfile_test_issue_mz1133_2": 1,

	"Dockerfile_test_issue_mz1230_no_index":              1,
	"Dockerfile_test_issue_mz1230_no_push_tar":           1,
	"Dockerfile_test_issue_mz1230_tar_no_index":          1,
	"Dockerfile_test_require_digest_fail":                1,
	"Dockerfile_test_issue_mz1378":                       1,
	"Dockerfile_test_issue_mz1375_fail":                  1,
	"Dockerfile_test_issue_mz1375_arg_fail":              1,
	"Dockerfile_test_issue_mz1375_empty_arg_fail":        1,
	"Dockerfile_test_issue_mz1375_stage_fail":            1,
	"Dockerfile_test_issue_mz1374":                       1,
	"Dockerfile_test_issue_mz1567":                       1,
	"Dockerfile_test_verify_layer_digest":                1,
	"Dockerfile_test_issue_mz1539":                       1,
	"Dockerfile_test_issue_mz1713_artifact":              1,
	"Dockerfile_test_confine_context_root_local":         1,
	"Dockerfile_test_confine_context_root_subpath":       1,
	"Dockerfile_test_confine_context_root_tar_subpath":   1,
	"Dockerfile_test_confine_context_root_dangling":      1,
	"Dockerfile_test_confine_context_root_kaniko":        1,
	"Dockerfile_test_confine_context_root_cwd_slash":     1,
	"Dockerfile_test_confine_run_secret_parent":          1,
	"Dockerfile_test_confine_run_cache_symlink":          1,
	"Dockerfile_test_confine_run_tmpfs_symlink":          1,
	"Dockerfile_test_confine_dockerfile_symlink":         1,
	"Dockerfile_test_confine_trace_symlink_dockerignore": 1,
}

var expectErrOutput = map[string]string{
	"Dockerfile_test_issue_mz1539":                       "could not parse reference",
	"Dockerfile_test_issue_mz1713_artifact":              "is not an image config",
	"Dockerfile_test_issue_cg326_1":                      "is not allowed: references parent directory",
	"Dockerfile_test_issue_mz1140":                       "must fit a 32 bit id",
	"Dockerfile_test_issue_mz1564_1":                     "invalid whiteout entry",
	"Dockerfile_test_add_404":                            "invalid response status 404",
	"Dockerfile_test_issue_3373_1":                       "digest mismatch",
	"Dockerfile_test_issue_3373_2":                       "checksum requires HTTP(S) sources",
	"Dockerfile_test_issue_3373_3":                       "digest mismatch",
	"Dockerfile_test_issue_3373_4":                       "checksum can't be specified for multiple sources",
	"Dockerfile_test_issue_mz1160_1":                     "in the kaniko directory",
	"Dockerfile_test_issue_mz1160_2":                     "in the kaniko directory",
	"Dockerfile_test_issue_mz1160_3":                     "in the kaniko directory",
	"Dockerfile_test_issue_mz1160_4":                     "in the kaniko directory",
	"Dockerfile_test_issue_mz1764_2":                     "in the kaniko directory",
	"Dockerfile_test_issue_mz1764_3":                     "in the kaniko directory",
	"Dockerfile_test_issue_mz1764_4":                     "in the kaniko directory",
	"Dockerfile_test_issue_mz1764_6":                     "in the kaniko directory",
	"Dockerfile_test_issue_mz881":                        "x509: certificate signed by unknown authority",
	"Dockerfile_test_issue_mz1133_2":                     "--link needs a numeric USER or --chown",
	"Dockerfile_test_issue_mz1230_no_index":              "--index-file requires --provenance",
	"Dockerfile_test_issue_mz1230_no_push_tar":           "--provenance with --no-push stores the attestation only in --oci-layout-path",
	"Dockerfile_test_issue_mz1230_tar_no_index":          "--tar-path with --provenance requires --index-file",
	"Dockerfile_test_require_digest_fail":                "--require-digest:",
	"Dockerfile_test_issue_mz1378":                       "variables are not supported in --from",
	"Dockerfile_test_issue_mz1375_fail":                  "--require-add-checksum: ADD https://github.com/GoogleCloudPlatform/docker-credential-gcr/releases/download/v1.4.3/docker-credential-gcr_linux_386-1.4.3.tar.gz has no --checksum",
	"Dockerfile_test_issue_mz1375_arg_fail":              "--require-add-checksum: ADD https://github.com/GoogleCloudPlatform/docker-credential-gcr/releases/download/v1.4.3/docker-credential-gcr_linux_386-1.4.3.tar.gz has no --checksum",
	"Dockerfile_test_issue_mz1375_empty_arg_fail":        "invalid checksum digest format",
	"Dockerfile_test_issue_mz1375_stage_fail":            "--require-add-checksum: ADD https://github.com/GoogleCloudPlatform/docker-credential-gcr/releases/download/v1.4.3/docker-credential-gcr_linux_386-1.4.3.tar.gz has no --checksum",
	"Dockerfile_test_issue_mz1374":                       "resolves to excluded path",
	"Dockerfile_test_issue_mz1567":                       "refers to invalid stage",
	"Dockerfile_test_verify_layer_digest":                "verifying layer",
	"Dockerfile_test_confine_context_root_local":         "leads through a symlink",
	"Dockerfile_test_confine_context_root_subpath":       "leads through a symlink",
	"Dockerfile_test_confine_context_root_tar_subpath":   "leads through a symlink",
	"Dockerfile_test_confine_context_root_dangling":      "leads through a symlink at /confine-ctx/services/dangling",
	"Dockerfile_test_confine_context_root_kaniko":        "in the kaniko directory",
	"Dockerfile_test_confine_context_root_cwd_slash":     "leads through a symlink at /confine-ctx/services/api",
	"Dockerfile_test_confine_run_secret_parent":          "traverses symlink",
	"Dockerfile_test_confine_run_cache_symlink":          "traverses symlink",
	"Dockerfile_test_confine_run_tmpfs_symlink":          "traverses symlink",
	"Dockerfile_test_confine_dockerfile_symlink":         "outside build context",
	"Dockerfile_test_confine_trace_symlink_dockerignore": "outside build context",
}

var crossCompileArch = func() string {
	if runtime.GOARCH == "amd64" {
		return "arm64"
	}
	return "amd64"
}()

// Platform overrides for docker pull and diffoci, keyed by test name.
var platformMap = map[string]v1.Platform{
	"TestRun/test_Dockerfile_test_issue_mz1805":                  {OS: "linux", Architecture: "arm64"},
	"TestLayers/test_layer_Dockerfile_test_issue_mz1805":         {OS: "linux", Architecture: "arm64"},
	"TestRun/test_Dockerfile_test_cross_compile":                 {OS: "linux", Architecture: crossCompileArch},
	"TestLayers/test_layer_Dockerfile_test_cross_compile":        {OS: "linux", Architecture: crossCompileArch},
	"TestRun/test_Dockerfile_test_issue_mz1559":                  {OS: "linux", Architecture: crossCompileArch},
	"TestLayers/test_layer_Dockerfile_test_issue_mz1559":         {OS: "linux", Architecture: crossCompileArch},
	"TestRun/test_Dockerfile_test_issue_mz1559_scratch":          {OS: "linux", Architecture: crossCompileArch},
	"TestLayers/test_layer_Dockerfile_test_issue_mz1559_scratch": {OS: "linux", Architecture: crossCompileArch},
}

// Arguments to diffoci when comparing dockerfiles
var diffArgsMap = map[string][]string{
	// /root/.config 0x1c0 0x1ed
	// I suspect the issue is that /root/.config pre-exists,
	// it's where we store the docker credentials.
	"TestWithContext/test_with_context_issue-1020": {"--extra-ignore-files=root/.config/", "--extra-ignore-layer-length-mismatch"},
	// docker is wrong. we do copy the symlink correctly.
	"TestRun/test_Dockerfile_test_copy_symlink": {"--ignore-path=workdirAnother/relative_link"},
	// docker dereferences the symlink source, we preserve it, so dest/linkS diverges.
	"TestRun/test_Dockerfile_test_issue_mz921":   {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_multistage":    {"--extra-ignore-files=new", "--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_cross_compile": {"--platform=linux/" + crossCompileArch},
	// buildkit leaves files copied over identical ones out of the layer, we write them again.
	"TestRun/test_Dockerfile_test_issue_mz1121": {"--extra-ignore-files=root/.pyenv/lib/python,root/.pyenv/lib/os.py", "--extra-ignore-layer-length-mismatch"},
	// `COPY --from` touches the atime of copied files, so two builds differ in it.
	// diffoci only honors --ignore-file-atime together with --ignore-file-ctime.
	"TestWarmer/test_warmer_Dockerfile_test_issue_mz1212":        {"--ignore-file-atime", "--ignore-file-ctime"},
	"TestWarmer/test_warmer_Dockerfile_test_issue_mz1559_warmer": {"--ignore-file-atime", "--ignore-file-ctime"},
	// #mz155: `COPY --from` does not copy the timestamps from the source but touches new files with new timestamps.
	// To test this we have to deactivate `--ignore-file-timestamps`. This is achieved here by deactivating `--semantic` comparison,
	// which we pass by default, and then activating all the necessary ignores except file-timestamps.
	// We do ignore /tmp directory as the timestamp on that directory will be altered if we create a new file inside.
	// for some reason buildkit switches to USTAR instead of PAX format and we don't
	"TestRun/test_Dockerfile_test_issue_mz155": {"--semantic=false", "--ignore-history", "--ignore-file-meta-format", "--ignore-file-atime", "--ignore-file-ctime", "--extra-ignore-files=tmp/"},
	// We enforce predefined ARGs are identical by dumping them to a file
	"TestRun/test_Dockerfile_test_pre_defined_build_args": {"--extra-ignore-file-content=false"},
	// mz1548: the resolved ARG values are dumped to /out
	"TestRun/test_Dockerfile_test_issue_mz1548": {"--extra-ignore-file-content=false"},
	// mz1648: the extracted fifos are stat'ed into /fifo.stat
	"TestRun/test_Dockerfile_test_issue_mz1648": {"--extra-ignore-file-content=false"},
	// mz1387: the copied stage root lands in /
	"TestRun/test_Dockerfile_test_issue_mz1387": {"--extra-ignore-file-content=false"},
	// each matrix instance writes its variant to /variant
	"TestBake/test_bake_matrix/app-slim": {"--extra-ignore-file-content=false"},
	"TestBake/test_bake_matrix/app-full": {"--extra-ignore-file-content=false"},
	// kaniko leaves volume content out of the image without FF_KANIKO_SNAPSHOT_VOLUMES
	"TestBake/test_bake_volume/first": {"--extra-ignore-files=vol/", "--extra-ignore-layer-length-mismatch"},
	// mz511: We delete the builtin file /etc/nsswitch.conf to verify that secrets are persisted
	// But we discovered a new issue with this. For builtins, buildkit will emit "whiteout" files,
	// to remember that it was removed, we don't. So we end up with a diff in the resulting image.
	"TestRun/test_Dockerfile_test_issue_mz511": {"--ignore-path=etc/.wh.nsswitch.conf", "--extra-ignore-layer-length-mismatch"},
	// 1599: docker copies the fifo into /kaniko, we refuse to write there at all,
	// so the docker image keeps a /kaniko/tini our image never has.
	"TestRun/test_Dockerfile_test_issue_1599_2": {"--extra-ignore-files=kaniko/", "--extra-ignore-layer-length-mismatch"},
	// We never snapshot the live container mounts (/proc, /sys, /dev, /etc/hosts, /etc/hostname,
	// /etc/mtab, /var/run). Buildkit records them, as mountpoints of a RUN or as content of ADD/COPY.
	"TestRun/test_Dockerfile_test_add":             {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_1007":      {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_mz247":     {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_mz332":     {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_mz1152":    {"--extra-ignore-layer-length-mismatch"},
	"TestWithContext/test_with_context_issue-57":   {"--extra-ignore-layer-length-mismatch"},
	"TestWithContext/test_with_context_issue-1568": {"--extra-ignore-layer-length-mismatch"},
	"TestK8s/test_k8s_with_context_issue-57":       {"--extra-ignore-layer-length-mismatch"},
	"TestK8s/test_k8s_with_context_issue-1568":     {"--extra-ignore-layer-length-mismatch"},
	// We record a directory whose only change is its mtime, e.g. /tmp after a RUN created and
	// removed a file in it. Buildkit leaves it out of the layer.
	"TestRun/test_Dockerfile_test_meta_arg":      {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_969":     {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_1568":    {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_1837":    {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_cg188":   {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_run_tmpfs_mnt": {"--extra-ignore-layer-length-mismatch"},
	// Same as above, and the package IDs apt writes to eipp.log.xz depend on the package index,
	// which can differ between the two builds' apt-get update.
	"TestRun/test_Dockerfile_test_cache_install_oci": {"--extra-ignore-files=var/log/apt/eipp.log.xz", "--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_2066":        {"--extra-ignore-files=var/log/apt/eipp.log.xz", "--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_3393":        {"--extra-ignore-files=var/log/apt/eipp.log.xz", "--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_issue_cg73":        {"--extra-ignore-files=var/log/apt/eipp.log.xz", "--extra-ignore-layer-length-mismatch"},
	// Creating a cache mount target touches the mtime of its parent dirs, so they land in the layer.
	"TestRun/test_Dockerfile_test_issue_mz1666": {"--extra-ignore-layer-length-mismatch"},
	// We record a file that COPY or RUN rewrote with identical content and metadata.
	// Buildkit leaves the layer empty.
	"TestRun/test_Dockerfile_test_arg_blank_with_quotes":     {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_arg_multi":                 {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_arg_multi_with_quotes":     {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_copy_same_file_many_times": {"--extra-ignore-layer-length-mismatch"},
	"TestRun/test_Dockerfile_test_user_run":                  {"--extra-ignore-layer-length-mismatch"},
	"TestK8s/test_k8s_with_context_issue-1020":               {"--extra-ignore-layer-length-mismatch"},
	// The base image's WorkingDir is relative. We resolve WORKDIR sub to /relwd/sub, buildkit to /sub.
	"TestRun/test_Dockerfile_test_issue_mz725": {"--extra-ignore-layer-length-mismatch"},
}

// output check to do when building with kaniko
var outputChecks = map[string]func(string, []byte) error{
	"Dockerfile_test_issue_mz1785": func(_ string, out []byte) error {
		for _, s := range []string{
			"HINT EntrypointNotRunnable: ENTRYPOINT /start.sh needs /bin/bash, which does not exist in the image, add it to the final stage or change the #! line",
			"HINT EntrypointNotRunnable: HEALTHCHECK /usr/local/bin/healthcheck does not exist in the image, add it to the final stage",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}
		n := strings.Count(string(out), "HINT EntrypointNotRunnable:")
		if n != 2 {
			return fmt.Errorf("output must contain exactly two EntrypointNotRunnable hints, got %d", n)
		}
		return nil
	},
	"Dockerfile_test_issue_mz1804": func(_ string, out []byte) error {
		const prefix = "HINT ElfLoaderMissing: /app/server and 2 more need /"
		if !strings.Contains(string(out), prefix) {
			return fmt.Errorf("output must contain %s", prefix)
		}
		n := strings.Count(string(out), "HINT ElfLoaderMissing:")
		if n != 1 {
			return fmt.Errorf("output must contain exactly one ElfLoaderMissing hint, got %d", n)
		}
		return nil
	},
	"Dockerfile_test_issue_mz1805": func(_ string, out []byte) error {
		for _, s := range []string{
			"HINT ForeignArch: /app/server and 3 more are built for amd64, but the stage targets arm64, use the arm64 build or cross-compile for arm64",
			"HINT ForeignArch: /usr/local/bin/mainframe is built for s390x, but the stage targets arm64, use the arm64 build or cross-compile for arm64",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}
		n := strings.Count(string(out), "HINT ForeignArch:")
		if n != 2 {
			return fmt.Errorf("output must contain exactly two ForeignArch hints, got %d", n)
		}
		return nil
	},
	"Dockerfile_test_issue_mz1806": func(_ string, out []byte) error {
		for _, s := range []string{
			"HINT DanglingSymlink: /opt/venv/bin/python points to /build/python,",
			"HINT DanglingSymlink: /opt/tools/node points to /build/node,",
			"HINT BrokenShebang: /opt/venv/bin/pip names interpreter /build/venv/bin/python,",
			"HINT BrokenShebang: /opt/tools/tool names interpreter /build/ruby,",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}
		for _, rule := range []string{"DanglingSymlink", "BrokenShebang"} {
			n := strings.Count(string(out), "HINT "+rule+":")
			if n != 2 {
				return fmt.Errorf("output must contain exactly two %s hints, got %d", rule, n)
			}
		}
		return nil
	},
	"Dockerfile_test_arg_secret":   checkArgsNotPrinted,
	"Dockerfile_test_issue_mz1679": checkTrace(otlpStatusOK, ""),
	"Dockerfile_test_account_hint": func(_ string, out []byte) error {
		for _, rule := range []string{"HINT UserUnknown:", "HINT GroupUnknown:"} {
			if !strings.Contains(string(out), rule) {
				return fmt.Errorf("output must contain %s", rule)
			}
		}
		return nil
	},
	"Dockerfile_test_confine_trace_omit_dockerignore": func(df string, out []byte) error {
		err := checkTrace(otlpStatusOK, "")(df, out)
		if err != nil {
			return err
		}
		if bytes.Contains(out, []byte("SECRET_DF_SENTINEL")) {
			return errors.New("trace leaked Dockerfile content when omit is set")
		}
		if bytes.Contains(out, []byte("SECRET_IGNORE_SENTINEL")) {
			return errors.New("trace leaked .dockerignore content when omit is set")
		}
		return nil
	},
	"Dockerfile_test_confine_trace_symlink_dockerignore": func(df string, out []byte) error {
		err := checkTrace(otlpStatusError, "outside build context")(df, out)
		if err != nil {
			return err
		}
		if bytes.Contains(out, []byte("kaniko.dockerignore.content")) {
			return errors.New("trace exported symlinked .dockerignore outside build context")
		}
		return nil
	},
	"Dockerfile_test_issue_mz1462": func(_ string, out []byte) error {
		// TestRun has network access, so a wiped cache dir would fall back to the registry.
		// Planning already hits the cache before any stage runs, so only a hit after the wipe counts.
		wipe := "Deleting filesystem..."
		s := "Found sha256:cb64bbe7fa613666c234e1090e91427314ee18ec6420e9426cf4e7f314056813 in local cache"
		_, afterWipe, found := strings.Cut(string(out), wipe)
		if !found || !strings.Contains(afterWipe, s) {
			return fmt.Errorf("output must contain %s after %s", s, wipe)
		}
		return nil
	},
	"Dockerfile_test_issue_mz1691": func(_ string, out []byte) error {
		s := "#969 kaniko does not support '--network'"
		if strings.Contains(string(out), s) {
			return fmt.Errorf("output must not contain %s", s)
		}
		return nil
	},
	"Dockerfile_test_reproducible_mounted_base": func(_ string, out []byte) error {
		if strings.Contains(string(out), "shared-base: stored") {
			return fmt.Errorf("output must not contain shared-base: stored")
		}
		return nil
	},
	"Dockerfile_test_issue_mz1121": func(_ string, out []byte) error {
		for _, s := range []string{
			"HINT SnapshotCacheDir: 9B in 1 files under /var/lib/apt/lists",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.cache/pip",
			"HINT SnapshotVCSDir: 4B in 1 files under /src/.git, use ADD <git url>",
			"HINT SnapshotVCSDir: 6B in 1 files under /src/.hg, remove it in the same RUN",
			"HINT SnapshotVCSDir: 3B in 1 files under /copied/.svn, copied from stage vcs, remove it in that stage or copy a narrower path",
			"HINT SnapshotUnchanged: 14B in 2 files under /root/.pyenv/lib copied from stage build are identical to the files already there, copy only what that stage changed",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}
		return nil
	},
	"Dockerfile_test_snapshot_hints": func(_ string, out []byte) error {
		for _, s := range []string{
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.cache/ty, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.mypy_cache, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.cache/uv, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.cache/pypoetry, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.cache/ms-playwright, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.pnpm-store, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.local/share/pnpm/store, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.bun/install/cache, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /go/pkg/mod/cache, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.cargo/git, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /var/cache/dnf, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /var/cache/yum, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.bundle/cache, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.cache/composer, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 12B in 2 files under 2 __pycache__ directories in /app, set ARG PYTHONDONTWRITEBYTECODE=1",
			"HINT SnapshotCacheDir: 6B in 1 files under /.pytest_cache, remove it in the same RUN or build it in a separate stage",
			"HINT SnapshotCacheDir: 6B in 1 files under /opt/conda/pkgs, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.nuget/packages, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.ivy2/cache, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.cache/coursier, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.ccache, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /root/.cache/bazel, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /app/node_modules/.cache, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /var/cache/zypp, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /var/cache/pacman/pkg, use RUN --mount=type=cache or remove it in the same RUN",
			"HINT SnapshotSensitiveFile: /root/.git-credentials, use RUN --mount=type=secret or remove it in the same RUN",
			"HINT SnapshotSensitiveFile: /root/.aws/credentials, use RUN --mount=type=secret or remove it in the same RUN",
			"HINT SnapshotSensitiveFile: /root/.ssh/id_rsa, use RUN --mount=type=secret or remove it in the same RUN",
			"HINT SnapshotMetadataRewrite: 2.097MB in /app/metadata-rewrite.bin added on line 64 had its metadata (mode/owner) rewritten, set ownership and permissions in the RUN that creates it",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}
		if strings.Contains(string(out), "HINT SnapshotSensitiveFile: /root/.netrc") {
			return fmt.Errorf("zero-byte /root/.netrc must not produce a hint")
		}
		if n := strings.Count(string(out), "HINT SnapshotMetadataRewrite:"); n != 1 {
			return fmt.Errorf("output must contain exactly one SnapshotMetadataRewrite hint, got %d", n)
		}
		return nil
	},
	"Dockerfile_test_issue_mz1814": func(_ string, out []byte) error {
		for _, s := range []string{
			"HINT SnapshotNonReproducible: /var/log/apt/history.log and 1 more record the build time, remove the log in the same RUN",
			"HINT SnapshotNonReproducible: /root/.wget-hsts records the build time, use wget --no-hsts or remove .wget-hsts in the same RUN",
			"HINT SnapshotNonReproducible: /app/a.pyc and 1 more record the build time, set ARG PYTHONDONTWRITEBYTECODE=1 and SOURCE_DATE_EPOCH=0",
			"HINT SnapshotNonReproducible: /app/a.gz records the build time, compress with gzip -n",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}
		if n := strings.Count(string(out), "HINT SnapshotNonReproducible:"); n != 4 {
			return fmt.Errorf("output must contain exactly 4 SnapshotNonReproducible hints, got %d", n)
		}
		return nil
	},
	"Dockerfile_test_snapshot_sensitive_context": func(_ string, out []byte) error {
		s := "HINT SnapshotSensitiveFile: /root/.netrc, exclude it in .dockerignore or provide it with RUN --mount=type=secret"
		if !strings.Contains(string(out), s) {
			return fmt.Errorf("output must contain %s", s)
		}
		return nil
	},
	"Dockerfile_test_env_secret_hint": func(_ string, out []byte) error {
		for _, s := range []string{
			"HINT EnvSecret: GH_TOKEN holds a token and is stored in the image config, use RUN --mount=type=secret,env=GH_TOKEN",
			"HINT EnvSecret: GH_PAIR holds a token and is stored in the image config, use RUN --mount=type=secret,env=GH_PAIR",
			"HINT EnvSecret: DB_URL holds a token and is stored in the image config, use RUN --mount=type=secret,env=DB_URL",
			"HINT ArgSecret: GH_TOKEN holds a token, which can end up in the image history, consider RUN --mount=type=secret,env=GH_TOKEN",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}
		for _, key := range []string{"PLACEHOLDER", "DB_EXAMPLE"} {
			if strings.Contains(string(out), "HINT EnvSecret: "+key) {
				return fmt.Errorf("low-entropy %s must not produce a hint", key)
			}
		}
		return nil
	},
	"Dockerfile_test_run_secret_hint": func(_ string, out []byte) error {
		const message = "HINT RunSecret: RUN contains a token that can be stored in the image history, use RUN --mount=type=secret"
		count := 0
		for line := range strings.SplitSeq(string(out), "\n") {
			_, hintText, found := strings.Cut(line, "HINT RunSecret:")
			if found {
				count++
				if strings.TrimSpace(hintText) != strings.TrimPrefix(message, "HINT RunSecret: ") {
					return fmt.Errorf("unexpected RunSecret hint: %s", line)
				}
			}
		}
		if count != 2 {
			return fmt.Errorf("output must contain exactly two RunSecret hints, got %d", count)
		}
		return nil
	},
	"Dockerfile_test_env_build_only_hint": func(_ string, out []byte) error {
		for _, s := range []string{
			"HINT EnvBuildOnly: DEBIAN_FRONTEND only affects the build and is stored in the image config, use ARG DEBIAN_FRONTEND",
			"HINT EnvBuildOnly: https_proxy is stored in the image config, it is a predefined ARG, pass it with --build-arg https_proxy",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}
		if strings.Contains(string(out), "HINT EnvBuildOnly: PYTHONDONTWRITEBYTECODE") {
			return fmt.Errorf("PYTHONDONTWRITEBYTECODE must not produce a hint")
		}
		return nil
	},
	"Dockerfile_test_snapshot_hints_removed_later": func(_ string, out []byte) error {
		for _, s := range []string{
			"HINT SnapshotRemovedLater: 18B in 2 files under /tmp/dl added on line 5 are deleted again and still take space in the image, remove them in the same RUN",
			"HINT SnapshotRemovedLater: 4B in /tmp/ctx/foo added on line 6 is deleted again and still takes space in the image, use RUN --mount=type=bind if only one RUN needs it, or exclude it in .dockerignore",
			"HINT SnapshotRemovedLater: 9B in /tmp/build/tool.deb copied from stage build on line 7 is deleted again and still takes space in the image, use RUN --mount=type=bind,from=<stage> or remove it in that stage",
			"HINT SnapshotRemovedLater: 113B in /tmp/arc/mz1122.tar.gz added on line 8 is deleted again and still takes space in the image, use ADD to unpack it, or RUN --mount=type=bind",
			"HINT SnapshotRemovedLater: 27B in /tmp/gz/mz1122.txt.gz added on line 9 is deleted again and still takes space in the image, use RUN --mount=type=bind if only one RUN needs it, or exclude it in .dockerignore",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}
		return nil
	},
	"Dockerfile_test_issue_mz1666": func(_ string, out []byte) error {
		for _, s := range []string{
			"HINT SnapshotCacheDir: 6B in 1 files under /var/cache/pip, use RUN --mount=type=cache,target=/var/cache/pip or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /var/cache/uv, use RUN --mount=type=cache,target=/var/cache/uv or remove it in the same RUN",
			"HINT SnapshotCacheDir: 6B in 1 files under /opt/cargo/registry, use RUN --mount=type=cache,target=/opt/cargo/registry or remove it in the same RUN",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}
		for _, s := range []string{"under /opt/cargo/bin", "under /opt/cargo,", "under /var/cache/gobuild"} {
			if strings.Contains(string(out), s) {
				return fmt.Errorf("output must not contain %s", s)
			}
		}
		return nil
	},
	"Dockerfile_test_snapshotter_ignorelist": func(_ string, out []byte) error {
		for _, s := range []string{
			"Adding whiteout for /dev",
		} {
			if strings.Contains(string(out), s) {
				return fmt.Errorf("output must not contain %s", s)
			}
		}

		for _, s := range []string{
			"Resolved symlink /hello to /dev/null",
			"Path /dev/null is ignored, ignoring it",
		} {
			if !strings.Contains(string(out), s) {
				return fmt.Errorf("output must contain %s", s)
			}
		}

		return nil
	},
}

var cacheHitOutputChecks = map[string]func(string, []byte) error{
	"Dockerfile_test_run_secret_hint": func(_ string, out []byte) error {
		if n := strings.Count(string(out), "Found cached layer"); n < 4 {
			return fmt.Errorf("expected four cached RUN layers, got %d", n)
		}
		return nil
	},
	"Dockerfile_test_cache_shared_base": func(_ string, out []byte) error {
		if !strings.Contains(string(out), "Eliminating stage") {
			return fmt.Errorf("output must contain Eliminating stage")
		}
		if strings.Contains(string(out), "shared-base: stored") {
			return fmt.Errorf("output must not contain shared-base: stored")
		}
		return nil
	},
	"Dockerfile_test_issue_mz334": func(_ string, out []byte) error {
		for _, cmd := range []string{
			"COPY --from=first /blubb /blubb",
			"COPY --from=third /bli /bli",
			"COPY --from=debian:13.7 /etc/os-release /external-os-release",
		} {
			if !strings.Contains(string(out), "Cache hit via inferred cross-stage key for cmd: "+cmd) {
				return fmt.Errorf("expected inferred-key cache hit for %q but found none in output", cmd)
			}
		}
		return nil
	},
}

// The annotations a pushed image carries, on the index if the tag resolves to one and on
// the image manifests. "" asserts the key is unset, {present} that it is set,
// {git.revision} is the commit of this checkout and {base.digest} the digest of the image
// named by org.opencontainers.image.base.name. Keys not listed are not checked.
var expectedAnnotations = map[string]struct{ Index, Manifest map[string]string }{
	"Dockerfile_test_issue_mz1227": {Manifest: map[string]string{
		"org.opencontainers.image.created":     "{present}",
		"org.opencontainers.image.revision":    "{git.revision}",
		"org.opencontainers.image.version":     "",
		"org.opencontainers.image.base.name":   "docker.io/library/alpine@sha256:5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a",
		"org.opencontainers.image.base.digest": "{base.digest}",
	}},
	"Dockerfile_test_issue_mz1227_ci": {Manifest: map[string]string{
		"org.opencontainers.image.source":   "https://gitlab.example.com/group/project",
		"org.opencontainers.image.url":      "https://gitlab.example.com/group/project",
		"org.opencontainers.image.revision": "{git.revision}",
		"org.opencontainers.image.version":  "v1.2.3",
	}},
	"Dockerfile_test_issue_mz1227_detached": {Manifest: map[string]string{
		"org.opencontainers.image.source": "https://gitlab.example.com/fork/project",
	}},
	"Dockerfile_test_issue_mz1227_merged_result": {Manifest: map[string]string{
		"org.opencontainers.image.source": "https://gitlab.example.com/group/project",
	}},
	"Dockerfile_test_issue_mz1227_mismatch": {Manifest: map[string]string{
		"org.opencontainers.image.revision": "{git.revision}",
		"org.opencontainers.image.version":  "",
	}},
	"Dockerfile_test_issue_mz1227_reproducible": {Manifest: map[string]string{
		"org.opencontainers.image.created":     "",
		"org.opencontainers.image.revision":    "",
		"org.opencontainers.image.base.name":   "docker.io/library/alpine@sha256:5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a",
		"org.opencontainers.image.base.digest": "{base.digest}",
	}},
	"Dockerfile_test_issue_mz1227_annotation": {Manifest: map[string]string{
		"org.opencontainers.image.revision": "override",
	}},
	"Dockerfile_test_issue_mz1227_squash": {Manifest: map[string]string{
		"org.opencontainers.image.base.name":   "docker.io/library/alpine@sha256:5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a",
		"org.opencontainers.image.base.digest": "{base.digest}",
	}},
	"Dockerfile_test_issue_mz1230": {
		Index: map[string]string{
			"org.opencontainers.image.created":   "{present}",
			"org.opencontainers.image.source":    "https://gitlab.example.com/group/project",
			"org.opencontainers.image.revision":  "{git.revision}",
			"org.opencontainers.image.base.name": "",
		},
		Manifest: map[string]string{
			"org.opencontainers.image.created":   "{present}",
			"org.opencontainers.image.revision":  "{git.revision}",
			"org.opencontainers.image.base.name": "docker.io/library/alpine@sha256:5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a",
		},
	},
	"Dockerfile_test_issue_mz1230_reproducible": {
		Index: map[string]string{
			"org.opencontainers.image.created":  "",
			"org.opencontainers.image.revision": "{git.revision}",
		},
		Manifest: map[string]string{
			"org.opencontainers.image.created":   "",
			"org.opencontainers.image.revision":  "",
			"org.opencontainers.image.base.name": "docker.io/library/alpine@sha256:5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a",
		},
	},
	"Dockerfile_test_issue_mz1230_oci": {
		Index:    map[string]string{"org.opencontainers.image.revision": "override"},
		Manifest: map[string]string{"org.opencontainers.image.revision": "override"},
	},
	"Dockerfile_test_confine_git_ref": {
		Manifest: map[string]string{
			"org.opencontainers.image.revision": "",
			"org.opencontainers.image.source":   "",
		},
	},
	"Dockerfile_test_confine_git_dir": {
		Manifest: map[string]string{
			"org.opencontainers.image.revision": "",
		},
	},
}

// {image.digest} is the digest of the image the attestation is linked to, {git.revision}
// the commit of this checkout.
type attestation struct {
	ImageMediaType ggcrtypes.MediaType
	Subjects       []string
	BuilderID      string
	Dependencies   []provenance.ResourceDescriptor
	Timestamps     bool
}

var mz1230Dependencies = []provenance.ResourceDescriptor{
	{URI: "git+https://gitlab.example.com/group/project@v1.2.3", Digest: map[string]string{"gitCommit": "{git.revision}"}},
	{URI: "pkg:docker/alpine?digest=sha256:5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a&platform=linux%2Famd64", Digest: map[string]string{"sha256": "5ce5f501c457015c4b91f91a15ac69157d9b06f1a75cf9107bf2b62e0843983a"}},
}

var expectedAttestations = map[string]attestation{
	"Dockerfile_test_issue_mz1230": {
		ImageMediaType: ggcrtypes.DockerManifestSchema2,
		Subjects:       []string{"{image.digest}"},
		BuilderID:      "https://gitlab.example.com/group/project/-/jobs/1",
		Dependencies:   mz1230Dependencies,
		Timestamps:     true,
	},
	"Dockerfile_test_issue_mz1230_reproducible": {
		ImageMediaType: ggcrtypes.DockerManifestSchema2,
		Subjects:       []string{"{image.digest}"},
		BuilderID:      "https://gitlab.example.com/group/project/-/jobs/1",
		Dependencies:   mz1230Dependencies,
		Timestamps:     false,
	},
	"Dockerfile_test_issue_mz1230_oci": {
		ImageMediaType: ggcrtypes.OCIManifestSchema1,
		Subjects:       []string{"{image.digest}"},
		BuilderID:      "https://gitlab.example.com/group/project/-/jobs/1",
		Dependencies:   mz1230Dependencies,
		Timestamps:     true,
	},
}

// Digest for debian:13.7 (see baseImageToCache)
const debian137Digest = "15a71cc87173e191d5046f9c4288db4e8954b67f92e48d9587087826b0afe562"

// expectedWarnings maps a Dockerfile name to a warning substring that must appear in its output.
// Dockerfiles listed here are required to emit that warning; all others must emit no warnings.
var expectedWarnings = map[string]string{
	"Dockerfile_test_issue_mz1227_mismatch": "not at the pipeline's commit",
	// mz640: COPY to /kaniko (ignored path) must warn rather than silently skip.
	"Dockerfile_test_issue_mz560": "Skipping copy targeting kaniko directory",
	// mz936: the read-only store makes both stages degrade to a registry fetch, each warning.
	"Dockerfile_test_issue_mz936": "shared-base:",
	// mz1007: the test disables FF_KANIKO_SHARED_BASE_CACHE, which the flag registry warns about.
	"Dockerfile_test_issue_mz1007": "feature flags explicitly disabled, please create an issue for your use-case: FF_KANIKO_SHARED_BASE_CACHE",
	"Dockerfile_test_issue_mz1427": "resuming blob",
	"Dockerfile_test_issue_mz1713": "Base image config has media type",
	// mz991: the repro needs a MAINTAINER, which the buildkit linter warns about.
	// With FF_KANIKO_MAINTAINER off kaniko warns a second time when it skips it.
	"Dockerfile_test_issue_mz991": "is deprecated",
	// The buildkit linter warns on every MAINTAINER instruction.
	"Dockerfile_test_maintainer": "Maintainer instruction is deprecated in favor of using label",
	// 1599: a fifo COPY into /kaniko must warn and be skipped like any other file.
	"Dockerfile_test_issue_1599_2":                     "Skipping copy targeting kaniko directory",
	"Dockerfile_test_issue_cg533":                      "Skipping hardlink probe",
	"Dockerfile_test_digest_retry":                     "Retrying operation",
	"Dockerfile_test_mounted_symlink_kaniko":           "which leads into an ignored path",
	"Dockerfile_test_mounted_symlink_below_target":     "which leads into an ignored path",
	"Dockerfile_test_issue_mz1371":                     "which leads into an ignored path",
	"Dockerfile_test_confine_git_ref":                  "Not reading the source of the build context from git, resolving HEAD",
	"Dockerfile_test_confine_mounted_symlink_nonmount": "contains a non-mount ignored path",
	"Dockerfile_test_confine_kaniko_dir_flag":          "Skipping copy targeting kaniko directory",
}

func checkNoWarnings(dockerfile string, out []byte) error {
	expected, hasExpected := expectedWarnings[dockerfile]
	found := false
	for line := range strings.SplitSeq(string(out), "\n") {
		if !strings.Contains(line, "WARN") {
			continue
		}
		if hasExpected && strings.Contains(line, expected) {
			found = true
			continue
		}
		return fmt.Errorf("unexpected WARN in output: %s", line)
	}
	if hasExpected && !found {
		return fmt.Errorf("expected WARN %q not found in output", expected)
	}
	return nil
}

// OTLP numbers status codes differently from the otel Go API.
const (
	otlpStatusOK    = 1
	otlpStatusError = 2
)

func checkTrace(wantCode int, wantMessage string) func(string, []byte) error {
	return func(_ string, out []byte) error {
		i := bytes.Index(out, []byte(`{"resourceSpans"`))
		if i < 0 {
			return errors.New("no trace in output")
		}
		var doc struct {
			ResourceSpans []struct {
				ScopeSpans []struct {
					Spans []struct {
						TraceID string `json:"traceId"`
						Name    string `json:"name"`
						Status  struct {
							Code    int    `json:"code"`
							Message string `json:"message"`
						} `json:"status"`
					} `json:"spans"`
				} `json:"scopeSpans"`
			} `json:"resourceSpans"`
		}
		err := json.NewDecoder(bytes.NewReader(out[i:])).Decode(&doc)
		if err != nil {
			return fmt.Errorf("unmarshaling trace: %w", err)
		}
		if len(doc.ResourceSpans) != 1 || len(doc.ResourceSpans[0].ScopeSpans) != 1 {
			return errors.New("trace does not have one resource and one scope")
		}
		for _, s := range doc.ResourceSpans[0].ScopeSpans[0].Spans {
			if s.Name != "build" {
				continue
			}
			if len(s.TraceID) != 32 {
				return fmt.Errorf("traceId %q is not hex", s.TraceID)
			}
			if s.Status.Code != wantCode {
				return fmt.Errorf("build span status code = %d, want %d (%s)", s.Status.Code, wantCode, s.Status.Message)
			}
			if !strings.Contains(s.Status.Message, wantMessage) {
				return fmt.Errorf("build span status message %q does not mention %q", s.Status.Message, wantMessage)
			}
			return nil
		}
		return errors.New("trace has no build span")
	}
}

// Checks if argument are not printed in output.
// Argument may be passed through --build-arg key=value manner or --build-arg key with key in environment
func checkArgsNotPrinted(dockerfile string, out []byte) error {
	for _, arg := range argsMap[dockerfile] {
		argSplitted := strings.Split(arg, "=")
		if len(argSplitted) == 2 {
			if idx := bytes.Index(out, []byte(argSplitted[1])); idx >= 0 {
				return fmt.Errorf("argument value %s for argument %s displayed in output", argSplitted[1], argSplitted[0])
			}
		} else if len(argSplitted) == 1 {
			if envs, ok := envsMap[dockerfile]; ok {
				for _, env := range envs {
					envSplitted := strings.Split(env, "=")
					if len(envSplitted) == 2 {
						if idx := bytes.Index(out, []byte(envSplitted[1])); idx >= 0 {
							return fmt.Errorf("argument value %s for argument %s displayed in output", envSplitted[1], argSplitted[0])
						}
					}
				}
			}
		}
	}
	return nil
}

// GetDockerImage constructs the name of the docker image that would be built with
// dockerfile if it was tagged with imageRepo.
func GetDockerImage(imageRepo, dockerfile string) string {
	return strings.ToLower(imageRepo + dockerPrefix + dockerfile)
}

// GetKanikoImage constructs the name of the kaniko image that would be built with
// dockerfile if it was tagged with imageRepo.
func GetKanikoImage(imageRepo, dockerfile string) string {
	return strings.ToLower(imageRepo + kanikoPrefix + dockerfile)
}

// GetVersionedKanikoImage versions constructs the name of the kaniko image that would be built
// with the dockerfile and versions it for cache testing
func GetVersionedKanikoImage(imageRepo, dockerfile string, version int) string {
	return strings.ToLower(imageRepo + kanikoPrefix + dockerfile + strconv.Itoa(version))
}

// FindDockerFiles will look for test docker files in the directory dir
// and match the files against dockerfilesPattern.
// If the file is one we are intentionally
// skipping, it will not be included in the returned list.
func FindDockerFiles(dir, dockerfilesPattern string) ([]string, error) {
	pattern := filepath.Join(dir, dockerfilesPattern)
	fmt.Printf("finding docker images with pattern %v\n", pattern)
	allDockerfiles, err := filepath.Glob(pattern)
	if err != nil {
		return []string{}, fmt.Errorf("failed to find docker files with pattern %s: %w", dockerfilesPattern, err)
	}

	var dockerfiles []string
	for _, dockerfile := range allDockerfiles {
		// Remove the leading directory from the path
		dockerfile = dockerfile[len("dockerfiles/"):]
		if !strings.HasSuffix(dockerfile, ".dockerignore") {
			dockerfiles = append(dockerfiles, dockerfile)
		}
	}
	return dockerfiles, err
}

type syncMap[K comparable, V any] struct{ m sync.Map }

func (s *syncMap[K, V]) LoadOrStore(key K, val V) (V, bool) {
	v, ok := s.m.LoadOrStore(key, val)
	return v.(V), ok
}

// DockerFileBuilder knows how to build docker files using both Kaniko and Docker and
// keeps track of which files have been built.
type DockerFileBuilder struct {
	// Holds all available docker files and whether or not they've been built
	filesBuilt                  syncMap[string, func() error]
	DockerfilesToIgnore         map[string]struct{}
	TestCacheDockerfiles        map[string]struct{}
	TestOCICacheDockerfiles     map[string]struct{}
	TestWarmerDockerfiles       map[string]struct{}
	TestMountDockerfiles        map[string]struct{}
	TestReproducibleDockerfiles map[string]struct{}
	TestKanikoOnlyDockerfiles   map[string]struct{}
}

// NewDockerFileBuilder will create a DockerFileBuilder initialized with dockerfiles, which
// it will assume are all as yet unbuilt.
func NewDockerFileBuilder() *DockerFileBuilder {
	d := DockerFileBuilder{}
	d.DockerfilesToIgnore = map[string]struct{}{}
	d.TestCacheDockerfiles = map[string]struct{}{
		"Dockerfile_test_cache":              {},
		"Dockerfile_test_cache_install":      {},
		"Dockerfile_test_cache_perm":         {},
		"Dockerfile_test_cache_copy":         {},
		"Dockerfile_test_cache_shared_base":  {},
		"Dockerfile_test_run_secret_hint":    {},
		"Dockerfile_test_issue_3429":         {},
		"Dockerfile_test_issue_workdir":      {},
		"Dockerfile_test_issue_add":          {},
		"Dockerfile_test_issue_empty":        {},
		"Dockerfile_test_issue_mz637":        {},
		"Dockerfile_test_issue_mz334":        {},
		"Dockerfile_test_issue_mz655":        {},
		"Dockerfile_test_issue_mz774":        {},
		"Dockerfile_test_issue_mz775":        {},
		"Dockerfile_test_issue_mz782":        {},
		"Dockerfile_test_issue_mz873":        {},
		"Dockerfile_test_issue_mz876_add":    {},
		"Dockerfile_test_issue_mz876_del":    {},
		"Dockerfile_test_issue_mz876_link":   {},
		"Dockerfile_test_issue_mz879":        {},
		"Dockerfile_test_issue_mz896":        {},
		"Dockerfile_test_issue_mz960":        {},
		"Dockerfile_test_issue_mz1133_cache": {},
		"Dockerfile_test_issue_mz1647_cache": {},
		"Dockerfile_test_issue_mz1201":       {},
	}
	d.TestOCICacheDockerfiles = map[string]struct{}{
		"Dockerfile_test_cache_oci":         {},
		"Dockerfile_test_cache_install_oci": {},
		"Dockerfile_test_cache_perm_oci":    {},
		"Dockerfile_test_cache_copy_oci":    {},
	}
	d.TestWarmerDockerfiles = map[string]struct{}{
		"Dockerfile_test_issue_mz320":            {},
		"Dockerfile_test_issue_mz1212":           {},
		"Dockerfile_test_issue_mz1559_warmer":    {},
		"Dockerfile_test_warmer_remote_bind_mnt": {},
	}
	d.TestMountDockerfiles = map[string]struct{}{
		"Dockerfile_test_issue_mz1007": {},
	}
	d.TestReproducibleDockerfiles = map[string]struct{}{
		"Dockerfile_test_copy_reproducible":         {},
		"Dockerfile_test_issue_mz731":               {},
		"Dockerfile_test_issue_mz851":               {},
		"Dockerfile_test_issue_mz1365":              {},
		"Dockerfile_test_reproducible_mounted_base": {},
	}
	d.TestKanikoOnlyDockerfiles = map[string]struct{}{
		"Dockerfile_test_issue_2567":     {},
		"Dockerfile_test_issue_cg326_2":  {},
		"Dockerfile_test_issue_cg326_3":  {},
		"Dockerfile_test_issue_cg533":    {},
		"Dockerfile_test_issue_mz444":    {},
		"Dockerfile_test_issue_mz455":    {},
		"Dockerfile_test_issue_mz473":    {},
		"Dockerfile_test_issue_mz560":    {},
		"Dockerfile_test_issue_mz1065":   {},
		"Dockerfile_test_issue_mz1427":   {},
		"Dockerfile_test_issue_mz661":    {},
		"Dockerfile_test_issue_mz992":    {},
		"Dockerfile_test_issue_mz1066":   {},
		"Dockerfile_test_issue_mz1133_1": {},
		// docker refuses to replace a directory with a symlink
		"Dockerfile_test_issue_mz876_symlink": {},
		// diffoci --semantic ignores history
		"Dockerfile_test_issue_mz1469":                      {},
		"Dockerfile_test_issue_mz1469_surplus":              {},
		"Dockerfile_test_issue_mz1469_surplus_reproducible": {},
		"Dockerfile_test_issue_1646":                        {},
		"Dockerfile_test_issue_mz1480":                      {},
		// docker sets none of these annotations
		"Dockerfile_test_issue_mz1227":               {},
		"Dockerfile_test_issue_mz1227_ci":            {},
		"Dockerfile_test_issue_mz1227_mismatch":      {},
		"Dockerfile_test_issue_mz1227_reproducible":  {},
		"Dockerfile_test_issue_mz1227_annotation":    {},
		"Dockerfile_test_issue_mz1227_detached":      {},
		"Dockerfile_test_issue_mz1227_merged_result": {},
		"Dockerfile_test_issue_mz1227_squash":        {},
		"Dockerfile_test_issue_mz1230":               {},
		"Dockerfile_test_issue_mz1230_reproducible":  {},
		"Dockerfile_test_issue_mz1230_oci":           {},
		"Dockerfile_test_issue_mz1230_tar":           {},
		// docker would take the tampered fetches
		"Dockerfile_test_digest_retry":                     {},
		"Dockerfile_test_confine_git_ref":                  {},
		"Dockerfile_test_confine_git_dir":                  {},
		"Dockerfile_test_confine_run_secret_symlink":       {},
		"Dockerfile_test_confine_mounted_symlink_nonmount": {},
		"Dockerfile_test_confine_trace_omit_dockerignore":  {},
		"Dockerfile_test_confine_kaniko_dir_flag":          {},
	}
	return &d
}

func addAuthFlags(flags []string) []string {
	dockerConfig := os.Getenv("HOME") + "/.docker/config.json"
	if util.FilepathExists(dockerConfig) {
		flags = append(flags, "-v", dockerConfig+":/root/.docker/config.json:ro", "-e", "DOCKER_CONFIG=/root/.docker")
	}
	return flags
}

func (d *DockerFileBuilder) BuildDockerImage(t *testing.T, imageRepo, dockerfilesPath, dockerfile, contextDir string) error {
	t.Logf("Building image for Dockerfile %s\n", dockerfile)

	var buildArgs []string
	buildArgFlag := "--build-arg"
	for _, arg := range argsMap[dockerfile] {
		buildArgs = append(buildArgs, buildArgFlag, arg)
	}
	buildArgs = append(buildArgs, buildArgFlag, "IMAGE_REPO="+imageRepo)

	// build docker image
	additionalFlags := append(buildArgs, additionalDockerFlagsMap[dockerfile]...)
	dockerImage := strings.ToLower(imageRepo + dockerPrefix + dockerfile)

	dockerArgs := []string{
		"build",
		"--no-cache",
		"-t", dockerImage,
	}

	if dockerfilesPath != "" {
		dockerArgs = append(dockerArgs, "-f", path.Join(dockerfilesPath, dockerfile))
	}

	dockerArgs = append(dockerArgs, contextDir)
	dockerArgs = append(dockerArgs, additionalFlags...)

	dockerCmd := exec.Command("docker", dockerArgs...)
	dockerCmd.Env = append(os.Environ(), envsMap[dockerfile]...)

	out, err := RunCommandWithoutTest(dockerCmd)
	if err != nil {
		return fmt.Errorf("failed to build image %s with docker command \"%s\": %w %s", dockerImage, dockerCmd.Args, err, string(out))
	}
	t.Logf("Build image for Dockerfile %s as %s. docker build output: %s \n", dockerfile, dockerImage, out)
	// mz507: push is kept as a separate step because Dockerfile_test_issue_519
	// still uses legacy builder and not buildkit
	pushCmd := exec.Command("docker", "push", dockerImage)
	out, err = RunCommandWithoutTest(pushCmd)
	if err != nil {
		return fmt.Errorf("failed to push image %s with docker command \"%s\": %w %s", dockerImage, pushCmd.Args, err, string(out))
	}
	return nil
}

// BuildImage will build dockerfile (located at dockerfilesPath) using both kaniko and docker.
// The resulting image will be tagged with imageRepo.
func (d *DockerFileBuilder) BuildImage(t *testing.T, config *integrationTestConfig, dockerfilesPath, dockerfile string) error {
	cwd := config.dir

	return d.BuildImageWithContext(t, config, dockerfilesPath, dockerfile, cwd)
}

// BuildKanikoImage builds dockerfile using only kaniko (no docker build).
func (d *DockerFileBuilder) BuildKanikoImage(t *testing.T, config *integrationTestConfig, dockerfilesPath, dockerfile string) ([]byte, error) {
	cwd := config.dir

	var buildArgs []string
	for _, arg := range argsMap[dockerfile] {
		buildArgs = append(buildArgs, "--build-arg", arg)
	}
	buildArgs = append(buildArgs, "--build-arg", "IMAGE_REPO="+config.imageRepo)

	additionalKanikoFlags := append([]string{"-c", buildContextPath}, additionalKanikoFlagsMap[dockerfile]...)

	kanikoImage := GetKanikoImage(config.imageRepo, dockerfile)
	return buildKanikoImage(t, dockerfilesPath, dockerfile, buildArgs, additionalKanikoFlags, kanikoImage,
		cwd, "", "")
}

func (d *DockerFileBuilder) BuildImageWithContext(t *testing.T, config *integrationTestConfig, dockerfilesPath, dockerfile, contextDir string) error {
	fn, _ := d.filesBuilt.LoadOrStore(dockerfile, sync.OnceValue(func() error {
		return d.buildImage(t, config, dockerfilesPath, dockerfile, contextDir)
	}))
	return fn()
}

func (d *DockerFileBuilder) buildImage(t *testing.T, config *integrationTestConfig, dockerfilesPath, dockerfile, contextDir string) error {
	imageRepo := config.imageRepo

	var buildArgs []string
	buildArgFlag := "--build-arg"
	for _, arg := range argsMap[dockerfile] {
		buildArgs = append(buildArgs, buildArgFlag, arg)
	}
	buildArgs = append(buildArgs, buildArgFlag, "IMAGE_REPO="+config.imageRepo)

	if err := d.BuildDockerImage(t, imageRepo, dockerfilesPath, dockerfile, contextDir); err != nil {
		return err
	}

	additionalKanikoFlags := append([]string{"-c", buildContextPath}, additionalKanikoFlagsMap[dockerfile]...)
	if _, ok := d.TestReproducibleDockerfiles[dockerfile]; ok {
		additionalKanikoFlags = append(additionalKanikoFlags, "--reproducible")
	}

	kanikoImage := GetKanikoImage(imageRepo, dockerfile)
	if _, err := buildKanikoImage(t, dockerfilesPath, dockerfile, buildArgs, additionalKanikoFlags, kanikoImage,
		contextDir, "", ""); err != nil {
		return err
	}

	return nil
}

// buildCachedImage builds the image for testing caching via kaniko where version is the nth time this image has been built
// An empty cacheRepo leaves the cache configuration to args.
func (d *DockerFileBuilder) buildCachedImage(t *testing.T, config *integrationTestConfig, cacheRepo, dockerfilesPath, dockerfile string, version int, args []string) error {
	imageRepo := config.imageRepo
	cwd := config.dir

	cacheFlag := "--cache=true"

	kanikoImage := GetVersionedKanikoImage(imageRepo, dockerfile, version)

	dockerRunFlags := []string{
		"run", "--net=host",
		"-v", cwd + ":/workspace",
	}
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	for _, envVariable := range envsMap[dockerfile] {
		dockerRunFlags = append(dockerRunFlags, "-e", envVariable)
	}
	executorImage := ExecutorImage
	if exec, ok := executorImages[dockerfile]; ok {
		executorImage = exec
	}

	rawBuildArgs := argsMap[dockerfile]
	if override, ok := argsMapVersion1[dockerfile]; version == 1 && ok {
		rawBuildArgs = override
	}
	var buildArgs []string
	for _, arg := range rawBuildArgs {
		buildArgs = append(buildArgs, "--build-arg", arg)
	}
	buildArgs = append(buildArgs, "--build-arg", "IMAGE_REPO="+config.imageRepo)

	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = append(dockerRunFlags, executorImage,
		"-f", path.Join(buildContextPath, dockerfilesPath, dockerfile),
		"-d", kanikoImage,
		"-c", buildContextPath,
		"--cache-dir", cacheDir)
	if cacheRepo != "" {
		dockerRunFlags = append(dockerRunFlags, cacheFlag, "--cache-repo", cacheRepo)
	}
	dockerRunFlags = append(dockerRunFlags, args...)
	dockerRunFlags = append(dockerRunFlags, buildArgs...)
	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	out, err := RunCommandWithoutTest(kanikoCmd)
	t.Logf("%s", out)

	if err != nil {
		return fmt.Errorf("failed to build cached image %s with kaniko command \"%s\": %w", kanikoImage, kanikoCmd.Args, err)
	}
	if outputCheck := outputChecks[dockerfile]; outputCheck != nil {
		if err := outputCheck(dockerfile, out); err != nil {
			return fmt.Errorf("output check failed for image %s with kaniko command : %w", kanikoImage, err)
		}
	}
	if version > 0 {
		if outputCheck := cacheHitOutputChecks[dockerfile]; outputCheck != nil {
			if err := outputCheck(dockerfile, out); err != nil {
				return fmt.Errorf("cache hit check failed for image %s: %w", kanikoImage, err)
			}
		}
	}
	if err := checkNoWarnings(dockerfile, out); err != nil {
		return err
	}
	return nil
}

func (d *DockerFileBuilder) buildCachedImageInContext(t *testing.T, config *integrationTestConfig, cacheRepo, dockerfile, contextDir string, version int, envs ...string) error {
	cwd := config.dir

	kanikoImage := GetVersionedKanikoImage(config.imageRepo, filepath.Base(contextDir), version)

	dockerRunFlags := []string{"run", "--net=host", "-v", cwd + ":/workspace"}
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	for _, envVariable := range envs {
		dockerRunFlags = append(dockerRunFlags, "-e", envVariable)
	}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = append(dockerRunFlags, ExecutorImage,
		"-f", path.Join(buildContextPath, dockerfile),
		"-c", path.Join(buildContextPath, contextDir),
		"-d", kanikoImage,
		"--cache=true",
		"--cache-copy-layers",
		"--cache-repo", cacheRepo,
		"--cache-dir", cacheDir)

	out, err := RunCommandWithoutTest(exec.Command("docker", dockerRunFlags...))
	t.Logf("%s", out)
	return err
}

func populateVolumeCache(t *testing.T, config *integrationTestConfig) error {
	fmt.Println("Populating warmer cache")
	cwd := config.dir
	cmd := []string{
		"run", "--net=host",
		"-v", cwd + ":/workspace",
	}
	for _, envVariable := range WarmerEnv {
		cmd = append(cmd, "-e", envVariable)
	}
	cmd = addAuthFlags(cmd)
	cmd = addCoverageFlags(cmd)
	cmd = append(cmd,
		WarmerImage,
		"-c", cacheDir,
		"-i", baseImageToCache,
	)

	warmerCmd := exec.Command("docker", cmd...)
	out, err := RunCommandWithoutTest(warmerCmd)
	t.Logf("%s", out)
	if err != nil {
		return fmt.Errorf("failed to warm kaniko cache: %w", err)
	}
	return nil
}

func populateDockerfileCache(t *testing.T, config *integrationTestConfig, dockerfile string) error {
	cmd := []string{
		"run", "--net=host",
		"-v", config.dir + ":/workspace",
	}
	for _, envVariable := range WarmerEnv {
		cmd = append(cmd, "-e", envVariable)
	}
	cmd = addAuthFlags(cmd)
	cmd = addCoverageFlags(cmd)
	cmd = append(cmd,
		WarmerImage,
		"-c", cacheDir,
		"-d", dockerfile,
	)

	warmerCmd := exec.Command("docker", cmd...)
	out, err := RunCommandWithoutTest(warmerCmd)
	t.Logf("%s", out)
	if err != nil {
		return fmt.Errorf("failed to warm Dockerfile images: %w", err)
	}
	return nil
}

// buildCachedImage builds the image for testing caching via kaniko warmer cache where version is the nth time this image has been built
func (d *DockerFileBuilder) buildWarmerImage(t *testing.T, config *integrationTestConfig, dockerfilesPath, dockerfile string, version int, args []string, cache bool) error {
	imageRepo := config.imageRepo
	cwd := config.dir

	kanikoImage := GetKanikoImage(imageRepo, "test_warmer_"+dockerfile) + strconv.Itoa(version)

	dockerRunFlags := []string{
		"run", "--net=host",
		"-v", cwd + ":/workspace:ro",
	}
	if cache {
		dockerRunFlags = append(dockerRunFlags,
			"--add-host", "index.docker.io:0.0.0.0",
			"--add-host", "registry-1.docker.io:0.0.0.0",
			"--add-host", "auth.docker.io:0.0.0.0",
		)
	}
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	executorImage := ExecutorImage
	if exec, ok := executorImages[dockerfile]; ok {
		executorImage = exec
	}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = append(dockerRunFlags, executorImage,
		"-f", path.Join(buildContextPath, dockerfilesPath, dockerfile),
		"-d", kanikoImage,
		"-c", buildContextPath,
		fmt.Sprintf("--cache=%t", cache),
		"--cache-dir", cacheDir,
		"--cache-run-layers=false",
		"--no-push-cache",
	)
	dockerRunFlags = append(dockerRunFlags, args...)
	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	out, err := RunCommandWithoutTest(kanikoCmd)
	t.Logf("%s", out)

	if err != nil {
		return fmt.Errorf("failed to build image %s with kaniko command \"%s\": %w", kanikoImage, kanikoCmd.Args, err)
	}
	if outputCheck := outputChecks[dockerfile]; outputCheck != nil {
		if err := outputCheck(dockerfile, out); err != nil {
			return fmt.Errorf("output check failed for image %s with kaniko command : %w", kanikoImage, err)
		}
	}
	if err := checkNoWarnings(dockerfile, out); err != nil {
		return err
	}
	return nil
}

// buildRelativePathsImage builds the images for testing passing relatives paths to Kaniko
func (d *DockerFileBuilder) buildRelativePathsImage(t *testing.T, config *integrationTestConfig, dockerfile, buildContextPath string) error {
	cwd := config.dir

	dockerImage := GetDockerImage(config.imageRepo, "test_relative_"+dockerfile)
	kanikoImage := GetKanikoImage(config.imageRepo, "test_relative_"+dockerfile)

	dockerArgs := []string{
		"build",
		"--push",
		"-t", dockerImage,
		"-f", dockerfile,
		"./context",
	}
	dockerArgs = append(dockerArgs, additionalDockerFlagsMap[dockerfile]...)
	dockerCmd := exec.Command("docker", dockerArgs...)

	out, err := RunCommandWithoutTest(dockerCmd)
	if err != nil {
		return fmt.Errorf("failed to build image %s with docker command \"%s\": %w %s", dockerImage, dockerCmd.Args, err, string(out))
	}

	dockerRunFlags := []string{"run", "--net=host", "-v", cwd + ":/workspace"}
	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	executorImage := ExecutorImage
	if exec, ok := executorImages[dockerfile]; ok {
		executorImage = exec
	}
	dockerRunFlags = addAuthFlags(dockerRunFlags)
	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = append(dockerRunFlags, executorImage,
		"-f", dockerfile,
		"-d", kanikoImage,
		"-c", ".",
		"--context-sub-path", buildContextPath)

	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	out, err = RunCommandWithoutTest(kanikoCmd)
	t.Logf("%s", out)

	if err != nil {
		return fmt.Errorf(
			"failed to build relative path image %s with kaniko command \"%s\": %w",
			kanikoImage, kanikoCmd.Args, err)
	}
	if outputCheck := outputChecks[dockerfile]; outputCheck != nil {
		if err := outputCheck(dockerfile, out); err != nil {
			return fmt.Errorf("output check failed for image %s with kaniko command : %w", kanikoImage, err)
		}
	}
	if err := checkNoWarnings(dockerfile, out); err != nil {
		return err
	}
	return nil
}

var extraDockerRunFlags = map[string]func(contextDir string) []string{
	// every mount below a pinned name needs a directory above it to be moved through, the depth
	// the reports have, for example /lib/firmware/nvidia/<version>/gsp.bin
	"Dockerfile_test_issue_mz753": func(ctx string) []string {
		return []string{"-v", filepath.Join(ctx, "testdata/Dockerfile.trivial") + ":/opt/driver/nvidia/lib.so:ro"}
	},
	// each mount pins one path the base image ships as a symlink
	"Dockerfile_test_issue_mz1073": func(ctx string) []string {
		lib := filepath.Join(ctx, "testdata/Dockerfile.trivial")
		flags := []string{}
		for _, dir := range []string{"/opt/driver", "/opt/driver/sub", "/opt/driver/link", "/opt/driver/far", "/opt/via"} {
			flags = append(flags, "-v", lib+":"+dir+"/nvidia/lib.so:ro")
		}
		return flags
	},
	"Dockerfile_test_issue_mz1565": func(ctx string) []string {
		return []string{"-v", ctx + ":/ctx[1]:ro"}
	},
	"Dockerfile_test_issue_cg574": func(ctx string) []string {
		return []string{"-v", ctx + `:/vol[1]/ctx\x:ro`}
	},
	"Dockerfile_test_issue_mz1644": func(ctx string) []string {
		return []string{"-v", ctx + ":/ctx dir:ro"}
	},
	"Dockerfile_test_mounted_symlink_kaniko": func(ctx string) []string {
		return []string{"-v", filepath.Join(ctx, "testdata/Dockerfile.trivial") + ":/data/lib.so:ro"}
	},
	"Dockerfile_test_issue_mz1371": func(ctx string) []string {
		return []string{"-v", filepath.Join(ctx, "testdata/Dockerfile.trivial") + ":/data/kaniko/lib.so:ro"}
	},
	"Dockerfile_test_mounted_symlink_below_target": func(ctx string) []string {
		lib := filepath.Join(ctx, "testdata/Dockerfile.trivial")
		return []string{"-v", lib + ":/data/sub/a/lib.so:ro", "-v", lib + ":/e/sub/a/lib.so:ro"}
	},
	"Dockerfile_test_issue_mz1702": func(ctx string) []string {
		return []string{"-v", filepath.Join(ctx, "testdata/Dockerfile.trivial") + ":/data/lib.so:ro"}
	},
	// both names of one pair are pinned, so the mount moves rather than the link
	"Dockerfile_test_issue_mz1113": func(ctx string) []string {
		lib := filepath.Join(ctx, "testdata/Dockerfile.trivial")
		return []string{"-v", lib + ":/opt/driver/nvidia/lib.so:ro", "-v", lib + ":/opt/real/other.so:ro"}
	},
	// each mount is a direct child of a pinned name, so no directory above it can carry it.
	// they sit under different names because only the first entry of a directory that cannot move
	// is checked, the exchange carries the rest
	"Dockerfile_test_issue_mz1172": func(ctx string) []string {
		lib := filepath.Join(ctx, "testdata/Dockerfile.trivial")
		return []string{"-v", lib + ":/z/lib.so:ro", "-v", lib + ":/y/lib.so:ro"}
	},
	// Mount any existing directory read-only over the shared-base store so storing
	// the base fails and both stages must degrade to a registry fetch, not panic.
	"Dockerfile_test_issue_mz936": func(ctx string) []string {
		return []string{"-v", filepath.Join(ctx, "testdata") + ":/kaniko/bases:ro"}
	},
	// Two filesystems in the rootfs, without needing privileges. Every tmpfs numbers
	// its own inodes from scratch, so both hand their first file the same inode number.
	"Dockerfile_test_issue_mz978": func(_ string) []string {
		return []string{"--tmpfs", "/data/a", "--tmpfs", "/data/b"}
	},
	"Dockerfile_test_issue_mz1065": func(_ string) []string {
		return []string{"--tmpfs", "/tmpdir:exec,size=512m"}
	},
	"Dockerfile_test_issue_mz881": func(_ string) []string {
		return []string{"-v", os.Getenv("TLS_REGISTRY_CERT") + ":/mz881/registry-ca.crt:ro"}
	},
	"Dockerfile_test_issue_mz1227": gitCheckout,
	"Dockerfile_test_issue_mz1227_ci": func(ctx string) []string {
		return append(gitCheckout(ctx), gitlabEnv(gitRevision(ctx))...)
	},
	"Dockerfile_test_issue_mz1227_mismatch": func(ctx string) []string {
		return append(gitCheckout(ctx), gitlabEnv("0000000000000000000000000000000000000000")...)
	},
	"Dockerfile_test_issue_mz1227_reproducible": gitCheckout,
	"Dockerfile_test_issue_mz1227_annotation":   gitCheckout,
	"Dockerfile_test_issue_mz1227_detached": func(ctx string) []string {
		return append(append(gitCheckout(ctx), gitlabEnv(gitRevision(ctx))...), forkMergeRequestEnv("detached")...)
	},
	"Dockerfile_test_issue_mz1227_merged_result": func(ctx string) []string {
		return append(append(gitCheckout(ctx), gitlabEnv(gitRevision(ctx))...), forkMergeRequestEnv("merged_result")...)
	},
	"Dockerfile_test_issue_mz1230": func(ctx string) []string {
		return append(gitlabJob(ctx), indexFileMount("Dockerfile_test_issue_mz1230")...)
	},
	"Dockerfile_test_issue_mz1230_reproducible": gitlabJob,
	"Dockerfile_test_issue_mz1230_oci":          gitlabJob,
	"Dockerfile_test_issue_mz1230_tar": func(_ string) []string {
		return indexFileMount("Dockerfile_test_issue_mz1230_tar")
	},
	"Dockerfile_test_confine_context_root_local":         symlinkContextMount("Dockerfile_test_confine_context_root_local"),
	"Dockerfile_test_confine_context_root_subpath":       symlinkContextMount("Dockerfile_test_confine_context_root_subpath"),
	"Dockerfile_test_confine_context_root_tar_subpath":   symlinkContextMount("Dockerfile_test_confine_context_root_tar_subpath"),
	"Dockerfile_test_confine_context_root_dangling":      symlinkContextMount("Dockerfile_test_confine_context_root_dangling"),
	"Dockerfile_test_confine_context_root_kaniko":        symlinkContextMount("Dockerfile_test_confine_context_root_kaniko"),
	"Dockerfile_test_confine_context_root_cwd_slash":     symlinkContextMountAtRoot("Dockerfile_test_confine_context_root_cwd_slash"),
	"Dockerfile_test_confine_git_ref":                    confinedGitRefMount("Dockerfile_test_confine_git_ref"),
	"Dockerfile_test_confine_git_dir":                    confinedGitDirMount("Dockerfile_test_confine_git_dir"),
	"Dockerfile_test_confine_dockerfile_symlink":         confinedDockerfileMount("Dockerfile_test_confine_dockerfile_symlink"),
	"Dockerfile_test_confine_trace_omit_dockerignore":    confinedTraceOmitMount("Dockerfile_test_confine_trace_omit_dockerignore"),
	"Dockerfile_test_confine_trace_symlink_dockerignore": confinedTraceSymlinkMount("Dockerfile_test_confine_trace_symlink_dockerignore"),
	"Dockerfile_test_confine_mounted_symlink_nonmount": func(_ string) []string {
		return []string{"--tmpfs", "/opt/gpu"}
	},
}

var historyDockerfiles = map[string]string{
	"Dockerfile_test_issue_mz1469":                      "RUN echo aligned > /aligned",
	"Dockerfile_test_issue_mz1469_surplus":              "RUN echo aligned > /aligned",
	"Dockerfile_test_issue_mz1469_surplus_reproducible": "RUN echo aligned > /aligned",
	"Dockerfile_test_issue_1646":                        "RUN echo aligned > /aligned",
	"Dockerfile_test_issue_mz1480":                      "RUN echo aligned > /aligned",
}

var indexFileDockerfiles = map[string]struct{}{
	"Dockerfile_test_issue_mz1230":     {},
	"Dockerfile_test_issue_mz1230_tar": {},
}

func indexFileDir(dockerfile string) string {
	return filepath.Join(os.TempDir(), "kaniko-index-"+dockerfile)
}

func indexFileMount(dockerfile string) []string {
	dir := indexFileDir(dockerfile)
	_ = os.RemoveAll(dir)
	_ = os.MkdirAll(dir, 0o777)
	return []string{"-v", dir + ":/index"}
}

func symlinkContextMount(dockerfile string) func(string) []string {
	return func(_ string) []string {
		dir := filepath.Join(os.TempDir(), "kaniko-confine-"+dockerfile)
		if err := writeSymlinkContext(dir); err != nil {
			panic(err)
		}
		return []string{"-v", dir + ":/confine-ctx:ro", "-w", "/confine-ctx"}
	}
}

func symlinkContextMountAtRoot(dockerfile string) func(string) []string {
	return func(_ string) []string {
		dir := filepath.Join(os.TempDir(), "kaniko-confine-"+dockerfile)
		err := writeSymlinkContext(dir)
		if err != nil {
			panic(err)
		}
		return []string{"-v", dir + ":/confine-ctx:ro", "-w", "/"}
	}
}

func confinedGitRefMount(dockerfile string) func(string) []string {
	return func(_ string) []string {
		dir := filepath.Join(os.TempDir(), "kaniko-confine-"+dockerfile)
		err := os.RemoveAll(dir)
		if err != nil {
			panic(err)
		}
		err = os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
		if err != nil {
			panic(err)
		}
		err = os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: ../../../etc/nsswitch.conf\n"), 0o644)
		if err != nil {
			panic(err)
		}
		err = os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[remote \"origin\"]\n\turl = https://example.com/org/repo.git\n"), 0o644)
		if err != nil {
			panic(err)
		}
		return []string{"-v", dir + ":/confine-git:ro"}
	}
}

func confinedGitDirMount(dockerfile string) func(string) []string {
	return func(_ string) []string {
		dir := filepath.Join(os.TempDir(), "kaniko-confine-"+dockerfile)
		err := os.RemoveAll(dir)
		if err != nil {
			panic(err)
		}
		for _, sub := range []string{"ctx", "outside"} {
			err = os.MkdirAll(filepath.Join(dir, sub), 0o755)
			if err != nil {
				panic(err)
			}
		}
		err = os.WriteFile(filepath.Join(dir, "outside", "HEAD"), []byte("0123456789abcdef0123456789abcdef01234567\n"), 0o644)
		if err != nil {
			panic(err)
		}
		err = os.WriteFile(filepath.Join(dir, "ctx", ".git"), []byte("gitdir: ../outside\n"), 0o644)
		if err != nil {
			panic(err)
		}
		return []string{"-v", dir + ":/confine-git:ro"}
	}
}

func confinedDockerfileMount(dockerfile string) func(string) []string {
	return func(_ string) []string {
		dir := filepath.Join(os.TempDir(), "kaniko-confine-"+dockerfile)
		err := os.RemoveAll(dir)
		if err != nil {
			panic(err)
		}
		err = os.MkdirAll(dir, 0o755)
		if err != nil {
			panic(err)
		}
		err = os.Symlink("/etc/nsswitch.conf", filepath.Join(dir, "Dockerfile"))
		if err != nil {
			panic(err)
		}
		return []string{"-v", dir + ":/confine-df:ro"}
	}
}

func confinedTraceOmitMount(dockerfile string) func(string) []string {
	return func(_ string) []string {
		dir := filepath.Join(os.TempDir(), "kaniko-confine-"+dockerfile)
		err := os.RemoveAll(dir)
		if err != nil {
			panic(err)
		}
		err = os.MkdirAll(dir, 0o755)
		if err != nil {
			panic(err)
		}
		err = os.WriteFile(filepath.Join(dir, "a"), []byte("ok\n"), 0o644)
		if err != nil {
			panic(err)
		}
		err = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM scratch\n# SECRET_DF_SENTINEL\nCOPY a /a\n"), 0o644)
		if err != nil {
			panic(err)
		}
		err = os.WriteFile(filepath.Join(dir, ".dockerignore"), []byte("SECRET_IGNORE_SENTINEL\n"), 0o644)
		if err != nil {
			panic(err)
		}
		return []string{"-v", dir + ":/confine-trace-omit:ro"}
	}
}

func confinedTraceSymlinkMount(dockerfile string) func(string) []string {
	return func(_ string) []string {
		dir := filepath.Join(os.TempDir(), "kaniko-confine-"+dockerfile)
		err := os.RemoveAll(dir)
		if err != nil {
			panic(err)
		}
		err = os.MkdirAll(dir, 0o755)
		if err != nil {
			panic(err)
		}
		err = os.WriteFile(filepath.Join(dir, "a"), []byte("ok\n"), 0o644)
		if err != nil {
			panic(err)
		}
		err = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM scratch\nCOPY a /a\n"), 0o644)
		if err != nil {
			panic(err)
		}
		err = os.Symlink("/etc/nsswitch.conf", filepath.Join(dir, ".dockerignore"))
		if err != nil {
			panic(err)
		}
		return []string{"-v", dir + ":/confine-trace-link:ro"}
	}
}

func writeSymlinkContext(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	for _, sub := range []string{"secret/sub", "services"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "secret", "config"), []byte("secret\n"), 0o644); err != nil {
		return err
	}
	links := map[string]string{
		"services/api":      "../secret",
		"services/dangling": ".docker",
		"services/kaniko":   "/kaniko",
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return writeSymlinkContextTar(filepath.Join(dir, "ctx.tar.gz"))
}

func writeSymlinkContextTar(dst string) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	gw := gzip.NewWriter(f)
	defer gw.Close()
	tw := tar.NewWriter(gw)
	defer tw.Close()
	return tw.WriteHeader(&tar.Header{
		Name:     "app",
		Typeflag: tar.TypeSymlink,
		Linkname: "..",
		Mode:     0o777,
	})
}

func gitlabJob(ctx string) []string {
	return append(append(gitCheckout(ctx), gitlabEnv(gitRevision(ctx))...), "-e", "CI_JOB_URL=https://gitlab.example.com/group/project/-/jobs/1")
}

func forkMergeRequestEnv(eventType string) []string {
	return []string{
		"-e", "CI_MERGE_REQUEST_EVENT_TYPE=" + eventType,
		"-e", "CI_MERGE_REQUEST_SOURCE_PROJECT_URL=https://gitlab.example.com/fork/project",
	}
}

// The context is mounted without the checkout around it. kaniko looks for .git upwards
// from the context, so it finds this one at the root. A worktree's .git file points at an
// absolute path, which is mounted where it is.
func gitCheckout(ctx string) []string {
	out, err := exec.Command("git", "-C", ctx, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir").Output()
	if err != nil {
		return nil
	}
	paths := strings.Split(string(out), "\n")
	dotGit := filepath.Join(paths[0], ".git")
	flags := []string{"-v", dotGit + ":/.git:ro"}
	if paths[1] != dotGit {
		flags = append(flags, "-v", paths[1]+":"+paths[1]+":ro")
	}
	return flags
}

func gitRevision(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func gitlabEnv(sha string) []string {
	return []string{
		"-e", "GITLAB_CI=true",
		"-e", "CI_COMMIT_SHA=" + sha,
		"-e", "CI_PROJECT_URL=https://gitlab.example.com/group/project",
		"-e", "CI_COMMIT_TAG=v1.2.3",
	}
}

func buildKanikoImage(
	t *testing.T,
	dockerfilesPath string,
	dockerfile string,
	buildArgs []string,
	kanikoArgs []string,
	kanikoImage string,
	contextDir string,
	tlsCACert string,
	dockerConfig string,
) ([]byte, error) {
	// build kaniko image
	additionalFlags := append(buildArgs, kanikoArgs...)
	additionalFlags = append(additionalFlags,
		"--digest-file=/dev/stdout",
		"--image-name-with-digest-file=/dev/stdout",
		"--image-name-tag-with-digest-file=/dev/stdout",
	)
	t.Logf("Going to build image with kaniko: %s, flags: %s \n", kanikoImage, additionalFlags)

	dockerRunFlags := []string{
		"run", "--net=host",
		"-v", contextDir + ":/workspace:ro",
	}

	dockerRunFlags = addKanikoEnvFlags(dockerRunFlags, t.Name())
	if env, ok := envsMap[dockerfile]; ok {
		for _, envVariable := range env {
			dockerRunFlags = append(dockerRunFlags, "-e", envVariable)
		}
	}

	if dockerConfig != "" {
		dockerRunFlags = append(dockerRunFlags, "-v", dockerConfig+":/kaniko/.docker/config.json:ro")
	} else {
		dockerRunFlags = addAuthFlags(dockerRunFlags)
	}

	kanikoDockerfilePath := path.Join(buildContextPath, dockerfilesPath, dockerfile)
	if dockerfilesPath == "" {
		kanikoDockerfilePath = path.Join(buildContextPath, "Dockerfile")
	}

	executorImage := ExecutorImage
	if exec, ok := executorImages[dockerfile]; ok {
		executorImage = exec
	}

	if tlsCACert != "" {
		dockerRunFlags = append(dockerRunFlags,
			"-v", tlsCACert+":/kaniko/ssl/certs/test-registry-ca.crt:ro")
	}

	if fn, ok := extraDockerRunFlags[dockerfile]; ok {
		dockerRunFlags = append(dockerRunFlags, fn(contextDir)...)
	}

	dockerRunFlags = addCoverageFlags(dockerRunFlags)
	dockerRunFlags = append(dockerRunFlags, executorImage,
		"-f", kanikoDockerfilePath,
		"-d", kanikoImage,
	)
	dockerRunFlags = append(dockerRunFlags, additionalFlags...)

	kanikoCmd := exec.Command("docker", dockerRunFlags...)

	out, err := RunCommandWithoutTest(kanikoCmd)
	t.Logf("%s", out)

	if err != nil {
		return out, fmt.Errorf("failed to build image %s with kaniko command \"%s\": %w", kanikoImage, kanikoCmd.Args, err)
	}
	if outputCheck := outputChecks[dockerfile]; outputCheck != nil {
		if err := outputCheck(dockerfile, out); err != nil {
			return out, fmt.Errorf("output check failed for image %s with kaniko command : %w", kanikoImage, err)
		}
	}
	if err := checkNoWarnings(dockerfile, out); err != nil {
		return out, err
	}
	return out, nil
}
