/*
Copyright 2026 OSS Container Tools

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

package golden

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	ggcrtypes "github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/opencontainers/go-digest"
	"github.com/osscontainertools/kaniko/cmd/executor/cmd"
	warmercmd "github.com/osscontainertools/kaniko/cmd/warmer/cmd"
	testbake "github.com/osscontainertools/kaniko/golden/testdata/test_bake"
	testbakecontextdockerfile "github.com/osscontainertools/kaniko/golden/testdata/test_bake_context_dockerfile"
	testbakefunctions "github.com/osscontainertools/kaniko/golden/testdata/test_bake_functions"
	testbakegroups "github.com/osscontainertools/kaniko/golden/testdata/test_bake_groups"
	testbakematrix "github.com/osscontainertools/kaniko/golden/testdata/test_bake_matrix"
	testbakesinglepass "github.com/osscontainertools/kaniko/golden/testdata/test_bake_single_pass"
	testbaketesttarget "github.com/osscontainertools/kaniko/golden/testdata/test_bake_test_target"
	testbakevariables "github.com/osscontainertools/kaniko/golden/testdata/test_bake_variables"
	testissuemz1126 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1126"
	testissuemz1128 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1128"
	testissuemz1133 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1133"
	testissuemz1212 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1212"
	testissuemz1233 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1233"
	testissuemz1280 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1280"
	testissuemz1346 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1346"
	testissuemz1349 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1349"
	testissuemz1372 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1372"
	testissuemz1420 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1420"
	testissuemz1427 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1427"
	testissuemz1658 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1658"
	testissuemz1746 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1746"
	testissuemz1778 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1778"
	testissuemz1794 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz1794"
	testissuemz195 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz195"
	testissuemz333 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz333"
	testissuemz334 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz334"
	testissuemz338 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz338"
	testissuemz480 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz480"
	testissuemz487 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz487"
	testissuemz523 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz523"
	testissuemz703 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz703"
	testissuemz791 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz791"
	testissuemz813 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz813"
	testissuemz822 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz822"
	testissuemz936 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz936"
	testissuemz989 "github.com/osscontainertools/kaniko/golden/testdata/test_issue_mz989"
	testissueneedsunpack "github.com/osscontainertools/kaniko/golden/testdata/test_issue_needsunpack"
	testtesttarget "github.com/osscontainertools/kaniko/golden/testdata/test_test_target"
	testunittests "github.com/osscontainertools/kaniko/golden/testdata/test_unittests"
	testwarmer "github.com/osscontainertools/kaniko/golden/testdata/test_warmer"
	testwarmeraddcache "github.com/osscontainertools/kaniko/golden/testdata/test_warmer_add_cache"
	testwarmerbake "github.com/osscontainertools/kaniko/golden/testdata/test_warmer_bake"
	testwarmerbindmount "github.com/osscontainertools/kaniko/golden/testdata/test_warmer_bindmount"
	testwarmercopyfrom "github.com/osscontainertools/kaniko/golden/testdata/test_warmer_copyfrom"
	testwarmernotarget "github.com/osscontainertools/kaniko/golden/testdata/test_warmer_no_target"
	testwarmeronbuildbindmount "github.com/osscontainertools/kaniko/golden/testdata/test_warmer_onbuild_bindmount"
	testwarmerrunmountbind "github.com/osscontainertools/kaniko/golden/testdata/test_warmer_run_mount_bind"
	testwarmertarget "github.com/osscontainertools/kaniko/golden/testdata/test_warmer_target"
	"github.com/osscontainertools/kaniko/golden/types"
	"github.com/osscontainertools/kaniko/pkg/addcache"
	"github.com/osscontainertools/kaniko/pkg/bake"
	"github.com/osscontainertools/kaniko/pkg/cache"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/executor"
	kremote "github.com/osscontainertools/kaniko/pkg/image/remote"
	"github.com/osscontainertools/kaniko/pkg/mounts"
	"github.com/osscontainertools/kaniko/pkg/warmer"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// mirrors pkg/executor/push.go
const cachePointerLabel = "kaniko.cache.pointer-target"

type fakeLayerCache struct {
	repo       string
	cachedKeys []string
	mediaType  ggcrtypes.MediaType
}

// fakeLayer stands in for a cache entry's layer. Its content is the key that found it, so its
// digest is derived rather than fixed by hand and stays stable across runs.
type fakeLayer struct {
	key       string
	mediaType ggcrtypes.MediaType
}

func (l *fakeLayer) Digest() (v1.Hash, error) { return l.hash() }
func (l *fakeLayer) DiffID() (v1.Hash, error) { return l.hash() }
func (l *fakeLayer) Size() (int64, error)     { return int64(len(l.key)), nil }

func (l *fakeLayer) MediaType() (ggcrtypes.MediaType, error) { return l.mediaType, nil }
func (l *fakeLayer) Compressed() (io.ReadCloser, error)      { return l.reader(), nil }

func (l *fakeLayer) Uncompressed() (io.ReadCloser, error) { return l.reader(), nil }

func (l *fakeLayer) hash() (v1.Hash, error) {
	return mounts.PlannedDigest(l.key), nil
}

func (l *fakeLayer) reader() io.ReadCloser {
	return io.NopCloser(strings.NewReader(l.key))
}

func (f *fakeLayerCache) RetrieveLayer(key string) (v1.Image, error) {
	if !slices.Contains(f.cachedKeys, key) {
		return nil, errors.New("could not find layer")
	}
	cf := &v1.ConfigFile{}
	cf.Config.Labels = map[string]string{cachePointerLabel: key}
	img, err := mutate.ConfigFile(empty.Image, cf)
	if err != nil {
		return nil, err
	}
	var layer v1.Layer = &fakeLayer{key: key, mediaType: f.mediaType}
	var tag name.Tag
	remoteCache := f.repo != "" && !strings.HasPrefix(f.repo, "oci:")
	if remoteCache {
		tag, err = name.NewTag(cache.Ref(f.repo, key), name.WeakValidation)
		remoteCache = err == nil
	}
	// Layers read through remote.Image are mountable, layers read from a layout are not.
	if remoteCache {
		layer = &remote.MountableLayer{Layer: layer, Reference: tag}
	}
	img, err = mutate.AppendLayers(img, layer)
	if err != nil {
		return nil, err
	}
	// The real registry cache records where it read from, and the plan reads that back.
	if config.FF.CrossRepoMount && remoteCache {
		mounts.RecordImage(img, tag.Context())
	}
	return img, nil
}

func renderCommand(env map[string]string, args []string) string {
	var parts []string

	if len(env) > 0 {
		keys := make([]string, 0, len(env))
		for k := range env {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, k := range keys {
			parts = append(parts, k+"="+env[k])
		}
	}

	parts = append(parts, strings.Join(args, " "))

	return strings.Join(parts, " ")
}

var allTests = map[string][]types.GoldenTests{
	"test_issue_mz195":       {testissuemz195.Tests},
	"test_issue_mz333":       {testissuemz333.Tests},
	"test_issue_mz334":       {testissuemz334.Tests},
	"test_issue_mz338":       {testissuemz338.Tests},
	"test_issue_mz487":       {testissuemz487.Tests},
	"test_issue_mz480":       {testissuemz480.Tests},
	"test_issue_mz523":       {testissuemz523.Tests, testissuemz523.FinalTests, testissuemz523.MetaTests, testissuemz523.VolumeTests},
	"test_issue_mz703":       {testissuemz703.Tests},
	"test_issue_mz791":       {testissuemz791.Tests},
	"test_issue_mz813":       {testissuemz813.Tests},
	"test_issue_mz822":       {testissuemz822.Tests},
	"test_issue_mz936":       {testissuemz936.Tests},
	"test_issue_mz989":       {testissuemz989.Tests},
	"test_issue_mz1128":      {testissuemz1128.Tests},
	"test_issue_mz1133":      {testissuemz1133.Tests},
	"test_issue_mz1233":      testissuemz1233.Tests,
	"test_issue_mz1280":      {testissuemz1280.Tests},
	"test_issue_mz1346":      {testissuemz1346.Tests},
	"test_issue_mz1372":      testissuemz1372.Tests,
	"test_issue_mz1427":      {testissuemz1427.Tests},
	"test_issue_mz1658":      {testissuemz1658.Tests},
	"test_issue_mz1746":      {testissuemz1746.Tests},
	"test_issue_mz1778":      {testissuemz1778.Tests},
	"test_issue_needsunpack": {testissueneedsunpack.Tests},
	"test_test_target":       {testtesttarget.Tests, testtesttarget.DirectTests},
	"test_unittests":         testunittests.Tests,
}
var update bool

// sync with the Preview profile in docs/feature-flags.md
var previewEnv = map[string]string{
	"FF_KANIKO_BAKE_DEFAULT_LAST_STAGE":      "1",
	"FF_KANIKO_BAKE_RESET_VOLUMES":           "1",
	"FF_KANIKO_CACHE_COPY_FROM":              "1",
	"FF_KANIKO_CACHE_IMAGE_INDEX":            "1",
	"FF_KANIKO_COPY_KEEP_DEST_OWNER":         "1",
	"FF_KANIKO_COPY_LINK":                    "1",
	"FF_KANIKO_COPY_SUBDIR_MODE":             "1",
	"FF_KANIKO_COPY_SYMLINK_OWNER":           "1",
	"FF_KANIKO_DEFER_CACHE_PUSH":             "1",
	"FF_KANIKO_FORMAT_INDEPENDENT_CACHE_KEY": "1",
	"FF_KANIKO_FROM_LEX_ONCE":                "1",
	"FF_KANIKO_FROM_PREDEFINED_ARGS":         "1",
	"FF_KANIKO_FROM_RESET":                   "1",
	"FF_KANIKO_ISOLATE_CACHE_PUSH":           "1",
	"FF_KANIKO_NATIVE_INIT":                  "1",
	"FF_KANIKO_RUN_HEREDOC_SCRIPT":           "1",
	"FF_KANIKO_RUN_NETWORK_NONE":             "1",
	"FF_KANIKO_SHARED_LAYER_CACHE":           "1",
	"FF_KANIKO_SKIP_CACHED_SOURCES":          "1",
	"FF_KANIKO_SKIP_UNREAD_SNAPSHOTS":        "1",
	"FF_KANIKO_SKIP_UNSET_BUILD_ARGS":        "1",
	"FF_KANIKO_SNAPSHOT_TRACK_CACHED_LAYERS": "1",
	"FF_KANIKO_WARMER_BUILD_ARGS":            "1",
	"FF_KANIKO_WARMER_PREDEFINED_ARGS":       "1",
}

func TestMain(m *testing.M) {
	flag.BoolVar(&update, "update", false, "Whether to update expected output instead of testing it")
	flag.Parse()
	kremote.GetImage = fakeRegistry(kremote.GetImage)
	exitCode := m.Run()
	os.Exit(exitCode)
}

func renderPlan(t *testing.T, opts *config.KanikoOptions, test types.GoldenTest, more ...*config.KanikoOptions) string {
	t.Helper()
	cacheMediaType := ggcrtypes.MediaType(test.CacheMediaType)
	if cacheMediaType == "" {
		cacheMediaType = ggcrtypes.DockerLayer
	}
	origNewLayerCache := executor.NewLayerCache
	executor.NewLayerCache = func(opts *config.KanikoOptions) cache.LayerCache {
		if test.CachedKeysByRepo != nil {
			sources := make(cache.Sources, 0, len(opts.CacheFrom))
			for _, repo := range opts.CacheFrom {
				sources = append(sources, &fakeLayerCache{repo: repo, cachedKeys: test.CachedKeysByRepo[repo], mediaType: cacheMediaType})
			}
			return sources
		} else {
			var repo string
			if len(opts.CacheFrom) > 0 {
				repo = opts.CacheFrom[0]
			}
			return &fakeLayerCache{repo: repo, cachedKeys: test.CachedKeys, mediaType: cacheMediaType}
		}
	}
	t.Cleanup(func() { executor.NewLayerCache = origNewLayerCache })

	var buf bytes.Buffer
	executor.Out = &buf
	bakeTargets := append([]*config.KanikoOptions{opts}, more...)
	if err := executor.BuildImages(bakeTargets, make(chan *executor.Output, len(bakeTargets))); err != nil {
		t.Error(err)
	}
	return buf.String()
}

// comparePlan diffs output against the golden plan at planPath, or rewrites it
// when -update is set.
func comparePlan(t *testing.T, planPath, output string) {
	t.Helper()
	if update {
		if err := os.WriteFile(planPath, []byte(output), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	expectedPlan, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	expected := strings.Trim(string(expectedPlan), "\n")
	if diff := cmp.Diff(expected, strings.Trim(output, "\n")); diff != "" {
		t.Errorf("plan mismatch (-expected +got):\n%s", diff)
	}
}

func TestRun(t *testing.T) {
	logrus.SetLevel(logrus.WarnLevel)

	for testName, testSuites := range allTests {
		t.Run(testName, func(t *testing.T) {
			testDir := filepath.Join("testdata", testName)
			for _, testSuite := range testSuites {
				t.Run(testSuite.Name, func(t *testing.T) {
					dockerfilePath := filepath.Join(testDir, testSuite.Dockerfile)
					for _, test := range testSuite.Tests {
						t.Run(renderCommand(test.Env, test.Args), func(t *testing.T) {
							t.Cleanup(config.InitFeatureFlags)
							for k, v := range previewEnv {
								t.Setenv(k, v)
							}
							for k, v := range test.Env {
								t.Setenv(k, v)
							}
							// Feature flags resolve once at startup; re-resolve so
							// this subtest's env takes effect, and restore afterwards.
							config.InitFeatureFlags()
							mounts.Reset()
							kremote.ResetManifestCache()

							opts := config.KanikoOptions{}
							exec := &cobra.Command{
								Use: "kaniko",
							}
							cmd.AddKanikoOptionsFlags(exec, &opts)

							args := []string{
								"--dryrun",
								"--dockerfile=" + dockerfilePath,
							}
							err := exec.ParseFlags(append(args, test.Args...))
							if err != nil {
								t.Fatal(err)
							}
							cmd.ValidateFlags(&opts)
							if err := cmd.ApplyTarget(&opts, bake.ResolvedTarget{Destination: opts.Destinations, CacheFrom: opts.CacheFrom, CacheTo: opts.CacheTo}); err != nil {
								t.Fatal(err)
							}

							output := renderPlan(t, &opts, test)
							comparePlan(t, filepath.Join(testDir, "plans", test.Plan), output)
						})
					}
				})
			}
		})
	}
}

var bakeTests = map[string][]types.GoldenTests{
	"test_bake":                    {testbake.Tests},
	"test_bake_context_dockerfile": {testbakecontextdockerfile.Tests},
	"test_bake_functions":          {testbakefunctions.Tests},
	"test_bake_groups":             {testbakegroups.Tests},
	"test_bake_matrix":             {testbakematrix.Tests},
	"test_bake_single_pass":        {testbakesinglepass.Tests},
	"test_bake_test_target":        {testbaketesttarget.Tests},
	"test_bake_variables":          {testbakevariables.Tests},
	"test_issue_mz1349":            {testissuemz1349.Tests},
	"test_issue_mz1420":            {testissuemz1420.Tests},
	"test_issue_mz1794":            {testissuemz1794.Tests},
}

func TestBake(t *testing.T) {
	logrus.SetLevel(logrus.WarnLevel)

	for testName, testSuites := range bakeTests {
		t.Run(testName, func(t *testing.T) {
			testDir, err := filepath.Abs(filepath.Join("testdata", testName))
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(testDir)
			for _, testSuite := range testSuites {
				t.Run(testSuite.Name, func(t *testing.T) {
					for _, test := range testSuite.Tests {
						t.Run(renderCommand(test.Env, test.Args), func(t *testing.T) {
							t.Cleanup(config.InitFeatureFlags)
							for k, v := range previewEnv {
								t.Setenv(k, v)
							}
							for k, v := range test.Env {
								t.Setenv(k, v)
							}
							// Feature flags resolve once at startup; re-resolve so
							// this subtest's env takes effect, and restore afterwards.
							config.InitFeatureFlags()
							mounts.Reset()
							kremote.ResetManifestCache()

							opts := config.KanikoOptions{}
							var set, vars []string
							exec := &cobra.Command{Use: "bake"}
							cmd.AddBakeFlags(exec, &opts, &set, &vars)
							args := []string{
								filepath.Join(testDir, "kaniko-bake.hcl"),
								"--dryrun",
								"--dockerfile=" + filepath.Join(testDir, testSuite.Dockerfile),
							}
							args = append(args, test.Args...)
							if err := exec.ParseFlags(args); err != nil {
								t.Fatal(err)
							}
							cmd.ValidateFlags(&opts)

							rest := exec.Flags().Args()
							targets, err := cmd.ConfigureFromBakefile(&opts, rest[0], rest[1:], set, vars)
							if err != nil {
								t.Fatal(err)
							}
							if err := cmd.ValidateBakeBuild(&opts, targets); err != nil {
								t.Fatal(err)
							}

							var output string
							var bakeTargets []*config.KanikoOptions
							for _, target := range targets {
								topts := opts
								if err := cmd.ApplyTarget(&topts, target); err != nil {
									t.Fatal(err)
								}
								if config.FF.BakeSinglePass {
									bakeTargets = append(bakeTargets, &topts)
									continue
								}
								output += renderPlan(t, &topts, test)
							}
							if len(bakeTargets) > 0 {
								output = renderPlan(t, bakeTargets[0], test, bakeTargets[1:]...)
							}
							comparePlan(t, filepath.Join(testDir, "plans", test.Plan), output)
						})
					}
				})
			}
		})
	}
}

func TestBakePrint(t *testing.T) {
	for testName, testSuites := range bakeTests {
		t.Run(testName, func(t *testing.T) {
			testDir, err := filepath.Abs(filepath.Join("testdata", testName))
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(testDir)
			for _, testSuite := range testSuites {
				t.Run(testSuite.Name, func(t *testing.T) {
					for _, test := range testSuite.Tests {
						t.Run(renderCommand(test.Env, test.Args), func(t *testing.T) {
							t.Cleanup(config.InitFeatureFlags)
							for k, v := range test.Env {
								t.Setenv(k, v)
							}
							config.InitFeatureFlags()
							opts := config.KanikoOptions{}
							var set, vars []string
							exec := &cobra.Command{Use: "bake"}
							cmd.AddBakeFlags(exec, &opts, &set, &vars)
							args := []string{
								filepath.Join(testDir, "kaniko-bake.hcl"),
								"--dockerfile=" + filepath.Join(testDir, testSuite.Dockerfile),
							}
							args = append(args, test.Args...)
							if err := exec.ParseFlags(args); err != nil {
								t.Fatal(err)
							}
							cmd.ValidateFlags(&opts)

							rest := exec.Flags().Args()
							targets, err := cmd.ConfigureFromBakefile(&opts, rest[0], rest[1:], set, vars)
							if err != nil {
								t.Fatal(err)
							}
							printed, err := bake.Print(targets)
							if err != nil {
								t.Fatal(err)
							}
							comparePlan(t, filepath.Join(testDir, "prints", test.Plan+".json"), string(printed)+"\n")
						})
					}
				})
			}
		})
	}
}

var warmerTests = map[string][]types.GoldenTests{
	"test_warmer":                   {testwarmer.Tests},
	"test_warmer_add_cache":         testwarmeraddcache.Tests,
	"test_warmer_no_target":         {testwarmernotarget.Tests},
	"test_warmer_target":            {testwarmertarget.Tests},
	"test_warmer_copyfrom":          {testwarmercopyfrom.Tests},
	"test_warmer_bindmount":         {testwarmerbindmount.Tests},
	"test_warmer_onbuild_bindmount": {testwarmeronbuildbindmount.Tests},
	"test_warmer_run_mount_bind":    {testwarmerrunmountbind.Tests},
	"test_issue_mz1126":             {testissuemz1126.Tests},
	"test_issue_mz1212":             {testissuemz1212.Tests},
}

// fakeRemoteImage derives the image and its index from its reference, so their digests are stable across runs.
func fakeRemoteImage(image string, _ config.RegistryOptions, _ string) (v1.Image, []byte, error) {
	cf := &v1.ConfigFile{}
	cf.Config.Labels = map[string]string{"ref": image}
	img, err := mutate.ConfigFile(empty.Image, cf)
	if err != nil {
		return nil, nil, err
	}
	index, err := mutate.Annotations(empty.Index, map[string]string{"ref": image}).(v1.ImageIndex).RawManifest()
	return img, index, err
}

// The content ignores the registry so a mirror serves the same image, and like go-containerregistry
// the layer keeps the reference it was pulled with.
func fakeRegistry(getImage func(name.Reference, ...remote.Option) (v1.Image, []byte, error)) func(name.Reference, ...remote.Option) (v1.Image, []byte, error) {
	return func(ref name.Reference, options ...remote.Option) (v1.Image, []byte, error) {
		host, _, _ := strings.Cut(ref.Context().RegistryStr(), ":")
		if !strings.HasSuffix(host, ".example.com") {
			return getImage(ref, options...)
		}
		content := ref.Context().RepositoryStr() + ":" + ref.Identifier()
		sum := sha256.Sum256([]byte(content))
		layer := &remote.MountableLayer{
			Layer:     &fakeLayer{key: hex.EncodeToString(sum[:]), mediaType: ggcrtypes.DockerLayer},
			Reference: ref,
		}
		cf := &v1.ConfigFile{}
		cf.Config.Labels = map[string]string{"ref": content}
		img, err := mutate.ConfigFile(empty.Image, cf)
		if err != nil {
			return nil, nil, err
		}
		img, err = mutate.AppendLayers(img, layer)
		return img, nil, err
	}
}

func fakeWarmerSources(t *testing.T, test types.GoldenTest) {
	t.Cleanup(config.InitFeatureFlags)
	for k, v := range previewEnv {
		t.Setenv(k, v)
	}
	for k, v := range test.Env {
		t.Setenv(k, v)
	}
	// Feature flags resolve once at startup; re-resolve so
	// this subtest's env takes effect, and restore afterwards.
	config.InitFeatureFlags()

	origRemote, origLocal := warmer.RemoteSource, warmer.LocalSource
	origLookup := warmer.AddSourceLookup
	warmer.RemoteSource = fakeRemoteImage
	warmer.LocalSource = func(_ *config.CacheOptions, key, _ string) (v1.Image, error) {
		if !slices.Contains(test.CachedKeys, key) {
			return nil, cache.NotFoundErr{}
		}
		return empty.Image, nil
	}
	warmer.AddSourceLookup = func(cacheDir string, checksum digest.Digest) (string, bool, error) {
		return addcache.Path(cacheDir, checksum), slices.Contains(test.CachedAddKeys, checksum.String()), nil
	}
	t.Cleanup(func() {
		warmer.RemoteSource, warmer.LocalSource, warmer.AddSourceLookup = origRemote, origLocal, origLookup
	})
}

func TestWarmer(t *testing.T) {
	logrus.SetLevel(logrus.ErrorLevel)

	for testName, testSuites := range warmerTests {
		t.Run(testName, func(t *testing.T) {
			testDir := filepath.Join("testdata", testName)
			for _, testSuite := range testSuites {
				t.Run(testSuite.Name, func(t *testing.T) {
					for _, test := range testSuite.Tests {
						t.Run(renderCommand(test.Env, test.Args), func(t *testing.T) {
							fakeWarmerSources(t, test)

							opts := config.WarmerOptions{}
							exec := &cobra.Command{Use: "warmer"}
							warmercmd.AddWarmerFlags(exec, &opts)
							args := []string{
								"--dryrun",
								"--dockerfile=" + filepath.Join(testDir, testSuite.Dockerfile),
							}
							err := exec.ParseFlags(append(args, test.Args...))
							if err != nil {
								t.Fatal(err)
							}

							var buf bytes.Buffer
							warmer.Out = &buf
							if err := warmer.WarmCache(&opts); err != nil {
								t.Error(err)
							}
							comparePlan(t, filepath.Join(testDir, "plans", test.Plan), buf.String())
						})
					}
				})
			}
		})
	}
}

var warmerBakeTests = map[string][]types.GoldenTests{
	"test_warmer_bake":      {testwarmerbake.Tests},
	"test_bake_test_target": {testbaketesttarget.WarmerTests},
	"test_issue_mz1420":     {testissuemz1420.WarmerTests},
	"test_issue_mz1794":     {testissuemz1794.WarmerTests},
}

func TestWarmerBake(t *testing.T) {
	logrus.SetLevel(logrus.ErrorLevel)

	for testName, testSuites := range warmerBakeTests {
		t.Run(testName, func(t *testing.T) {
			testDir, err := filepath.Abs(filepath.Join("testdata", testName))
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(testDir)
			for _, testSuite := range testSuites {
				t.Run(testSuite.Name, func(t *testing.T) {
					for _, test := range testSuite.Tests {
						t.Run(renderCommand(test.Env, test.Args), func(t *testing.T) {
							fakeWarmerSources(t, test)

							opts := config.WarmerOptions{}
							var set, vars []string
							exec := &cobra.Command{Use: "bake"}
							warmercmd.AddWarmerBakeFlags(exec, &opts, &set, &vars)
							args := []string{"--dryrun", filepath.Join(testDir, "kaniko-bake.hcl")}
							err := exec.ParseFlags(append(args, test.Args...))
							if err != nil {
								t.Fatal(err)
							}

							rest := exec.Flags().Args()
							targets, err := bake.Load(rest[0], rest[1:], set, vars)
							if err != nil {
								t.Fatal(err)
							}
							var buf bytes.Buffer
							warmer.Out = &buf
							err = warmercmd.WarmTargets(&opts, targets)
							if err != nil {
								t.Error(err)
							}
							comparePlan(t, filepath.Join(testDir, "plans", test.Plan), buf.String())
						})
					}
				})
			}
		})
	}
}
