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

package structuretest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
)

const supportedSchemaVersion = "2.0.0"

type Config struct {
	SchemaVersion      string              `json:"schemaVersion"`
	MetadataTest       *MetadataTest       `json:"metadataTest"`
	FileExistenceTests []FileExistenceTest `json:"fileExistenceTests"`
	FileContentTests   []FileContentTest   `json:"fileContentTests"`
	CommandTests       []any               `json:"commandTests"`
	LicenseTests       []any               `json:"licenseTests"`
}

type MetadataTest struct {
	EnvVars          []KeyValue      `json:"envVars"`
	Env              []KeyValue      `json:"env"`
	UnboundEnvVars   []UnboundEnvVar `json:"unboundEnvVars"`
	Labels           []KeyValue      `json:"labels"`
	ExposedPorts     []string        `json:"exposedPorts"`
	UnexposedPorts   []string        `json:"unexposedPorts"`
	Volumes          []string        `json:"volumes"`
	UnmountedVolumes []string        `json:"unmountedVolumes"`
	Entrypoint       *[]string       `json:"entrypoint"`
	Cmd              *[]string       `json:"cmd"`
	Workdir          *string         `json:"workdir"`
	User             *string         `json:"user"`
}

type KeyValue struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	IsRegex bool   `json:"isRegex"`
	re      *regexp.Regexp
}

// UnboundEnvVar accepts either a JSON string or a {"key": "..."} object.
type UnboundEnvVar struct {
	Key string `json:"key"`
}

func (u *UnboundEnvVar) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		return json.Unmarshal(trimmed, &u.Key)
	}
	var obj struct {
		Key string `json:"key"`
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	err := dec.Decode(&obj)
	if err != nil {
		return err
	}
	u.Key = obj.Key
	return nil
}

type FileExistenceTest struct {
	Name           string `json:"name"`
	Path           string `json:"path"`
	ShouldExist    *bool  `json:"shouldExist"`
	Permissions    string `json:"permissions"`
	UID            *int   `json:"uid"`
	GID            *int   `json:"gid"`
	IsExecutableBy string `json:"isExecutableBy"`
}

type FileContentTest struct {
	Name             string   `json:"name"`
	Path             string   `json:"path"`
	ExpectedContents []string `json:"expectedContents"`
	ExcludedContents []string `json:"excludedContents"`
	expectedRegexps  []*regexp.Regexp
	excludedRegexps  []*regexp.Regexp
}

func Load(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening structure config %s: %w", path, err)
	}
	cfg, parseErr := Parse(f)
	closeErr := f.Close()
	if parseErr != nil {
		return nil, fmt.Errorf("parsing structure config %s: %w", path, parseErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("closing structure config %s: %w", path, closeErr)
	}
	return cfg, nil
}

func Parse(r io.Reader) (*Config, error) {
	var cfg Config
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	err := dec.Decode(&cfg)
	if err != nil {
		return nil, err
	}
	var extra any
	err = dec.Decode(&extra)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("unexpected trailing data after JSON config: %w", err)
	}
	if err == nil {
		return nil, errors.New("unexpected trailing JSON value after config object")
	}
	err = cfg.validate()
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) validate() error {
	if c.SchemaVersion != "" && c.SchemaVersion != supportedSchemaVersion {
		return fmt.Errorf("unsupported schemaVersion %q, expected %q", c.SchemaVersion, supportedSchemaVersion)
	}
	if len(c.CommandTests) > 0 {
		return errors.New("commandTests are not supported by kaniko structure tests")
	}
	if len(c.LicenseTests) > 0 {
		return errors.New("licenseTests are not supported by kaniko structure tests")
	}
	if c.MetadataTest != nil {
		err := c.MetadataTest.validate()
		if err != nil {
			return err
		}
	}
	for i := range c.FileExistenceTests {
		err := c.FileExistenceTests[i].validate(i)
		if err != nil {
			return err
		}
	}
	for i := range c.FileContentTests {
		err := c.FileContentTests[i].validate(i)
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *MetadataTest) validate() error {
	err := validateKeyValues("envVars", m.EnvVars)
	if err != nil {
		return err
	}
	err = validateKeyValues("env", m.Env)
	if err != nil {
		return err
	}
	for i, u := range m.UnboundEnvVars {
		if u.Key == "" {
			return fmt.Errorf("metadataTest.unboundEnvVars[%d]: key must not be empty", i)
		}
	}
	return validateKeyValues("labels", m.Labels)
}

func validateKeyValues(section string, items []KeyValue) error {
	for i := range items {
		if items[i].Key == "" {
			return fmt.Errorf("metadataTest.%s[%d]: key must not be empty", section, i)
		}
		if items[i].IsRegex {
			re, err := regexp.Compile(items[i].Value)
			if err != nil {
				return fmt.Errorf("metadataTest.%s[%d] (%s): invalid regex %q: %w", section, i, items[i].Key, items[i].Value, err)
			}
			items[i].re = re
		}
	}
	return nil
}

func (f *FileExistenceTest) validate(idx int) error {
	if f.Name == "" {
		return fmt.Errorf("fileExistenceTests[%d]: name must not be empty", idx)
	}
	if f.Path == "" {
		return fmt.Errorf("fileExistenceTests[%d] (%s): path must not be empty", idx, f.Name)
	}
	if f.ShouldExist == nil {
		return fmt.Errorf("fileExistenceTests[%d] (%s): shouldExist must be set", idx, f.Name)
	}
	switch f.IsExecutableBy {
	case "", "owner", "group", "other", "any":
	default:
		return fmt.Errorf("fileExistenceTests[%d] (%s): invalid isExecutableBy %q (must be owner, group, other, or any)", idx, f.Name, f.IsExecutableBy)
	}
	return nil
}

func (f *FileContentTest) validate(idx int) error {
	if f.Name == "" {
		return fmt.Errorf("fileContentTests[%d]: name must not be empty", idx)
	}
	if f.Path == "" {
		return fmt.Errorf("fileContentTests[%d] (%s): path must not be empty", idx, f.Name)
	}
	var err error
	f.expectedRegexps, err = compileRegexps(f.ExpectedContents, fmt.Sprintf("fileContentTests[%d] (%s): invalid expectedContents regex", idx, f.Name))
	if err != nil {
		return err
	}
	f.excludedRegexps, err = compileRegexps(f.ExcludedContents, fmt.Sprintf("fileContentTests[%d] (%s): invalid excludedContents regex", idx, f.Name))
	return err
}

func compileRegexps(patterns []string, errPrefix string) ([]*regexp.Regexp, error) {
	compiled := make([]*regexp.Regexp, 0, len(patterns))
	for _, pat := range patterns {
		re, err := regexp.Compile(pat)
		if err != nil {
			return nil, fmt.Errorf("%s %q: %w", errPrefix, pat, err)
		}
		compiled = append(compiled, re)
	}
	return compiled, nil
}
