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

package policy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/sirupsen/logrus"
)

// Input is one Docker-style build input presented to a Rego policy.
type Input struct {
	Local bool        `json:"local,omitempty"`
	Image *ImageInput `json:"image,omitempty"`
	Git   *GitInput   `json:"git,omitempty"`
	HTTP  *HTTPInput  `json:"http,omitempty"`
}

// ImageInput describes an image reference and the resolved image metadata.
type ImageInput struct {
	Ref           string `json:"ref"`
	ResolvedRef   string `json:"resolvedRef"`
	IsCanonical   bool   `json:"isCanonical"`
	Digest        string `json:"digest"`
	Checksum      string `json:"checksum"`
	Host          string `json:"host"`
	Repo          string `json:"repo"`
	FullRepo      string `json:"fullRepo"`
	Tag           string `json:"tag"`
	Platform      string `json:"platform"`
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	HasProvenance bool   `json:"hasProvenance"`
	Attestations  []any  `json:"attestations"`
	Signatures    []any  `json:"signatures"`
}

// GitInput describes a Git repository and its resolved reference.
type GitInput struct {
	URL            string `json:"url"`
	Remote         string `json:"remote"`
	Schema         string `json:"schema"`
	Host           string `json:"host"`
	Ref            string `json:"ref"`
	Commit         string `json:"commit"`
	Checksum       string `json:"checksum"`
	CommitChecksum string `json:"commitChecksum"`
	IsTag          bool   `json:"isTag"`
	IsBranch       bool   `json:"isBranch"`
	IsCommitRef    bool   `json:"isCommitRef"`
	TagName        string `json:"tagName"`
	Branch         string `json:"branch"`
	IsAnnotatedTag bool   `json:"isAnnotatedTag"`
	SignedTag      bool   `json:"signedTag"`
	SignedCommit   bool   `json:"signedCommit"`
}

// HTTPInput describes a remote HTTP artifact.
type HTTPInput struct {
	URL       string `json:"url"`
	Schema    string `json:"schema"`
	Host      string `json:"host"`
	Path      string `json:"path"`
	Filename  string `json:"filename"`
	Checksum  string `json:"checksum"`
	MediaType string `json:"mediaType"`
	HasAuth   bool   `json:"hasAuth"`
}

// Policy is a Docker input policy evaluated by conftest.
type Policy struct {
	name    string
	content []byte
}

// BinaryDir returns the directory containing bundled external tools.
// It defaults to /kaniko and is updated when a custom kaniko dir is used.
var BinaryDir = func() string { return "/kaniko" }

// BinaryPath resolves the conftest binary. Tests override it.
var BinaryPath = func() string {
	return filepath.Join(BinaryDir(), "conftest")
}

// ErrUnavailable reports that this image does not bundle conftest.
var ErrUnavailable = errors.New("input policy is only supported in the executor:alpine-ci image, which bundles conftest")

// Available reports whether this executor image bundles conftest.
func Available() bool {
	fi, err := os.Stat(BinaryPath())
	return err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0
}

// NewHTTPInput parses an HTTP source and removes URL credentials from policy input.
func NewHTTPInput(rawURL, filename, checksum, mediaType string) (HTTPInput, error) {
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return HTTPInput{}, err
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return HTTPInput{}, fmt.Errorf("URL %q must include a scheme and host", rawURL)
	}
	if filename == "" {
		filename = path.Base(strings.TrimRight(parsed.Path, "/"))
		if filename == "." {
			filename = ""
		}
	}
	hasAuth := parsed.User != nil
	parsed.User = nil
	return HTTPInput{
		URL:       parsed.String(),
		Schema:    parsed.Scheme,
		Host:      parsed.Hostname(),
		Path:      parsed.RequestURI(),
		Filename:  filename,
		Checksum:  checksum,
		MediaType: mediaType,
		HasAuth:   hasAuth,
	}, nil
}

// Load returns a policy for path. If the file does not exist, no policy is applied.
// If the file exists but conftest is unavailable, a warning is logged and no policy is applied.
func Load(path string) (*Policy, error) {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading input policy %q: %w", path, err)
	}
	if !Available() {
		logrus.Warnf("FF_KANIKO_INPUT_POLICY is enabled and %q was found, but conftest is not available; skipping input policy enforcement (conftest is bundled only in the executor:alpine-ci image)", path)
		return nil, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading input policy %q: %w", path, err)
	}
	return &Policy{name: filepath.Base(path), content: content}, nil
}

type conftestOutput struct {
	Filename  string           `json:"filename"`
	Namespace string           `json:"namespace"`
	Successes *int             `json:"successes"`
	Failures  []conftestResult `json:"failures"`
}

type conftestResult struct {
	Msg string `json:"msg"`
}

// Evaluate checks one input against the compiled policy.
func (p *Policy) Evaluate(input Input) error {
	if p == nil {
		return nil
	}

	tmp, err := os.MkdirTemp("", "kaniko-policy-")
	if err != nil {
		return fmt.Errorf("creating input policy workspace: %w", err)
	}
	defer os.RemoveAll(tmp)

	inputPath := filepath.Join(tmp, "input.json")
	data, err := json.Marshal(input)
	if err != nil {
		return fmt.Errorf("marshaling input policy data: %w", err)
	}
	if err := os.WriteFile(inputPath, data, 0o600); err != nil {
		return fmt.Errorf("writing input policy data: %w", err)
	}

	// Copy the policy into a temp dir so conftest loads only this policy file.
	policyDir := filepath.Join(tmp, "policy")
	if err := os.Mkdir(policyDir, 0o700); err != nil {
		return fmt.Errorf("creating input policy dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(policyDir, p.name), p.content, 0o600); err != nil {
		return fmt.Errorf("copying input policy %q: %w", p.name, err)
	}

	binary := BinaryPath()
	var stdout, stderr bytes.Buffer
	// #nosec G204 -- binary comes from the executor image, policy/input paths are temp files.
	cmd := exec.Command(binary, "test", inputPath, "--policy", policyDir, "--namespace", "docker", "--output", "json", "--no-color")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()

	results, parseErr := parseConftestOutput(stdout.Bytes())
	if parseErr != nil {
		if err != nil {
			return fmt.Errorf("evaluating input policy with conftest: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
		return fmt.Errorf("parsing conftest output: %w", parseErr)
	}

	var messages []string
	for _, result := range results {
		for _, failure := range result.Failures {
			if failure.Msg == "" {
				return errors.New("parsing conftest output: failure has no message")
			}
			messages = append(messages, failure.Msg)
		}
	}
	if len(messages) == 0 && err != nil {
		// Conftest can fail for non-policy reasons (bad rego, bad flags etc).
		return fmt.Errorf("evaluating input policy with conftest: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if len(messages) > 0 {
		return fmt.Errorf("%s input denied by policy: %s", describe(input), strings.Join(messages, "; "))
	}
	return nil
}

func parseConftestOutput(out []byte) ([]conftestOutput, error) {
	out = bytes.TrimSpace(out)
	if len(out) == 0 {
		return nil, errors.New("empty output")
	}
	var results []conftestOutput
	if err := json.Unmarshal(out, &results); err != nil {
		return nil, fmt.Errorf("unrecognized output %q: %w", string(out), err)
	}
	if len(results) != 1 || results[0].Filename == "" || results[0].Namespace != "docker" || results[0].Successes == nil || *results[0].Successes < 0 {
		return nil, fmt.Errorf("unexpected result for one docker input: %q", string(out))
	}
	return results, nil
}

func describe(input Input) string {
	switch {
	case input.Image != nil:
		return fmt.Sprintf("image %q", input.Image.Ref)
	case input.Git != nil:
		return fmt.Sprintf("git source %q", safeURL(input.Git.Remote))
	case input.HTTP != nil:
		return fmt.Sprintf("HTTP source %q", safeURL(input.HTTP.URL))
	case input.Local:
		return "local"
	default:
		return "unknown"
	}
}

func safeURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User == nil {
		return raw
	}
	parsed.User = nil
	return parsed.String()
}
