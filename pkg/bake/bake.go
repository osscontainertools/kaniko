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

package bake

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

type Target struct {
	Name           string            `hcl:"name,label"`
	Context        string            `hcl:"context,optional"`
	ContextSubPath string            `hcl:"context_sub_path,optional"`
	Dockerfile     string            `hcl:"dockerfile,optional"`
	Target         string            `hcl:"target,optional"`
	Destination    []string          `hcl:"destination,optional"`
	CacheFrom      []string          `hcl:"cache_from,optional"`
	CacheTo        []string          `hcl:"cache_to,optional"`
	BuildArg       map[string]string `hcl:"build_arg,optional"`
}

type Variable struct {
	Name      string         `hcl:"name,label"`
	Default   hcl.Expression `hcl:"default,optional"`
	DeclRange hcl.Range      `hcl:",def_range"`
}

type Bakefile struct {
	Targets map[string]Target
}

type ResolvedTarget struct {
	ID             string            `json:"-"`
	Context        string            `json:"context,omitempty"`
	ContextSubPath string            `json:"context_sub_path,omitempty"`
	Dockerfile     string            `json:"dockerfile,omitempty"`
	Stage          string            `json:"target,omitempty"`
	Destination    []string          `json:"destination,omitempty"`
	CacheFrom      []string          `json:"cache_from,omitempty"`
	CacheTo        []string          `json:"cache_to,omitempty"`
	BuildArg       map[string]string `json:"build_arg,omitempty"`
}

func Parse(path string, vars map[string]string) (*Bakefile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading bakefile: %w", err)
	}
	f, diags := hclsyntax.ParseConfig(data, path, hcl.InitialPos)
	if diags.HasErrors() {
		return nil, diags
	}
	body, ok := f.Body.(*hclsyntax.Body)
	if !ok {
		return nil, fmt.Errorf("%s: bakefile is not in HCL native syntax", path)
	}
	diags = checkTargets(body)
	if diags.HasErrors() {
		return nil, diags
	}
	var declared struct {
		Variables []Variable `hcl:"variable,block"`
		Remain    hcl.Body   `hcl:",remain"`
	}
	diags = gohcl.DecodeBody(body, nil, &declared)
	if diags.HasErrors() {
		return nil, diags
	}
	values, err := resolveVariables(declared.Variables, vars)
	if err != nil {
		return nil, err
	}
	var decoded struct {
		Targets []Target `hcl:"target,block"`
	}
	diags = gohcl.DecodeBody(declared.Remain, &hcl.EvalContext{Variables: values}, &decoded)
	if diags.HasErrors() {
		return nil, diags
	}
	if len(decoded.Targets) == 0 {
		return nil, fmt.Errorf("%s: bakefile defines no targets", path)
	}
	b := &Bakefile{Targets: map[string]Target{}}
	for _, t := range decoded.Targets {
		b.Targets[t.Name] = t
	}
	return b, nil
}

// A variable is referenced by its bare name, as in docker-bake.hcl. An override takes
// the type of the default.
func resolveVariables(declared []Variable, overrides map[string]string) (map[string]cty.Value, error) {
	var diags hcl.Diagnostics
	byName := make(map[string]Variable, len(declared))
	for _, v := range declared {
		prev, dup := byName[v.Name]
		if dup {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Duplicate variable",
				Detail:   fmt.Sprintf("Variable %q is already defined at %s.", v.Name, prev.DeclRange),
				Subject:  v.DeclRange.Ptr(),
			})
		} else {
			byName[v.Name] = v
		}
	}
	if diags.HasErrors() {
		return nil, diags
	}
	for _, name := range slices.Sorted(maps.Keys(overrides)) {
		_, known := byName[name]
		if !known {
			return nil, fmt.Errorf("--var %q names no variable in the bakefile", name)
		}
	}

	values := make(map[string]cty.Value, len(byName))
	visiting := map[string]bool{}
	var resolve func(name string) hcl.Diagnostics
	resolve = func(name string) hcl.Diagnostics {
		v, isVariable := byName[name]
		_, done := values[name]
		switch {
		case !isVariable || done:
			return nil
		case visiting[name]:
			return hcl.Diagnostics{{
				Severity: hcl.DiagError,
				Summary:  "Variable cycle",
				Detail:   fmt.Sprintf("The default of variable %q depends on itself.", name),
				Subject:  v.DeclRange.Ptr(),
			}}
		}
		visiting[name] = true
		for _, traversal := range v.Default.Variables() {
			diags := resolve(traversal.RootName())
			if diags.HasErrors() {
				return diags
			}
		}
		value, diags := v.Default.Value(&hcl.EvalContext{Variables: values})
		if diags.HasErrors() {
			return diags
		}
		override, overridden := overrides[name]
		switch {
		case overridden && (value.IsNull() || value.Type().Equals(cty.String)):
			value = cty.StringVal(override)
		case overridden && value.Type().IsPrimitiveType():
			converted, err := convert.Convert(cty.StringVal(override), value.Type())
			if err != nil {
				return hcl.Diagnostics{{
					Severity: hcl.DiagError,
					Summary:  "Invalid variable override",
					Detail:   fmt.Sprintf("--var %s=%q is not a %s like the default: %s.", name, override, value.Type().FriendlyName(), err),
					Subject:  v.DeclRange.Ptr(),
				}}
			}
			value = converted
		case overridden:
			return hcl.Diagnostics{{
				Severity: hcl.DiagError,
				Summary:  "Invalid variable override",
				Detail:   fmt.Sprintf("--var cannot set %q, its default is a %s.", name, value.Type().FriendlyName()),
				Subject:  v.DeclRange.Ptr(),
			}}
		case value.IsNull():
			value = cty.StringVal("")
		}
		values[name] = value
		return nil
	}
	for _, v := range declared {
		diags := resolve(v.Name)
		if diags.HasErrors() {
			return nil, diags
		}
	}
	return values, nil
}

// Keys a docker-bake.hcl would use. The bakefile keeps kaniko's own vocabulary, so
// point at the kaniko spelling rather than accepting both.
var bakeHints = map[string]string{
	"tags":       "use destination",
	"args":       "use build_arg",
	"platforms":  "use the --custom-platform flag",
	"inherits":   "which is not supported",
	"cache-from": "use cache_from",
	"cache-to":   "use cache_to",
}

func checkTargets(body *hclsyntax.Body) hcl.Diagnostics {
	var diags hcl.Diagnostics
	seen := map[string]hcl.Range{}
	for _, block := range body.Blocks {
		if block.Type != "target" || len(block.Labels) != 1 {
			continue
		}
		name := block.Labels[0]
		prev, dup := seen[name]
		if dup {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Duplicate target",
				Detail:   fmt.Sprintf("Target %q is already defined at %s.", name, prev),
				Subject:  block.DefRange().Ptr(),
			})
		}
		seen[name] = block.DefRange()
		attrs := slices.SortedFunc(maps.Values(block.Body.Attributes), func(a, b *hclsyntax.Attribute) int {
			return a.NameRange.Start.Byte - b.NameRange.Start.Byte
		})
		for _, attr := range attrs {
			hint, known := bakeHints[attr.Name]
			if known {
				diags = append(diags, &hcl.Diagnostic{
					Severity: hcl.DiagError,
					Summary:  "Unsupported argument",
					Detail:   fmt.Sprintf("%q is a docker-bake.hcl key, %s.", attr.Name, hint),
					Subject:  attr.NameRange.Ptr(),
				})
			}
		}
	}
	return diags
}

func Load(path string, selection, set, vars []string) ([]ResolvedTarget, error) {
	values := make(map[string]string, len(vars))
	for _, v := range vars {
		name, value, ok := strings.Cut(v, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("invalid --var %q, want <name>=<value>", v)
		}
		values[name] = value
	}
	bakefile, err := Parse(path, values)
	if err != nil {
		return nil, err
	}
	targets, err := bakefile.Resolve(selection)
	if err != nil {
		return nil, err
	}
	overrides := make([]Override, 0, len(set))
	for _, s := range set {
		o, err := ParseOverride(s)
		if err != nil {
			return nil, err
		}
		overrides = append(overrides, o)
	}
	if err := ApplyOverrides(targets, overrides); err != nil {
		return nil, err
	}
	for i := range targets {
		t := &targets[i]
		remote := strings.Contains(t.Context, "://")
		// A relative dockerfile in a remote context is joined once the context is unpacked.
		if t.Dockerfile != "" && t.Context != "" && !filepath.IsAbs(t.Dockerfile) && !strings.Contains(t.Dockerfile, "://") && !remote {
			t.Dockerfile = filepath.Join(t.Context, t.Dockerfile)
		}
	}
	return targets, nil
}

func (b *Bakefile) Resolve(selected []string) ([]ResolvedTarget, error) {
	var ids []string
	if len(selected) == 0 {
		ids = make([]string, 0, len(b.Targets))
		for id := range b.Targets {
			ids = append(ids, id)
		}
		sort.Strings(ids)
	} else {
		ids = make([]string, 0, len(selected))
		for _, id := range selected {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}

	resolved := make([]ResolvedTarget, 0, len(ids))
	for _, id := range ids {
		t, ok := b.Targets[id]
		if !ok {
			return nil, fmt.Errorf("unknown target %q", id)
		}
		stage := t.Target
		if stage == "" {
			stage = id
		}
		resolved = append(resolved, ResolvedTarget{
			ID:             id,
			Context:        t.Context,
			ContextSubPath: t.ContextSubPath,
			Dockerfile:     t.Dockerfile,
			Stage:          stage,
			Destination:    t.Destination,
			CacheFrom:      t.CacheFrom,
			CacheTo:        t.CacheTo,
			BuildArg:       maps.Clone(t.BuildArg),
		})
	}
	return resolved, nil
}

type Override struct {
	Target string
	Field  string
	Value  string
}

func (t ResolvedTarget) BuildArgs() []string {
	args := make([]string, 0, len(t.BuildArg))
	for _, k := range slices.Sorted(maps.Keys(t.BuildArg)) {
		args = append(args, k+"="+t.BuildArg[k])
	}
	return args
}

func Print(targets []ResolvedTarget) ([]byte, error) {
	byID := make(map[string]ResolvedTarget, len(targets))
	for _, t := range targets {
		byID[t.ID] = t
	}
	return json.MarshalIndent(map[string]any{"target": byID}, "", "  ")
}

func ParseOverride(s string) (Override, error) {
	key, value, ok := strings.Cut(s, "=")
	if !ok {
		return Override{}, fmt.Errorf("invalid --set %q, want <target>.<field>=<value>", s)
	}
	target, field, ok := strings.Cut(key, ".")
	if !ok || target == "" || field == "" {
		return Override{}, fmt.Errorf("invalid --set %q, want <target>.<field>=<value>", s)
	}
	return Override{Target: target, Field: field, Value: value}, nil
}

func ApplyOverrides(targets []ResolvedTarget, overrides []Override) error {
	idx := make(map[string]int, len(targets))
	for i, t := range targets {
		idx[t.ID] = i
	}
	dests := map[int][]string{}
	froms := map[int][]string{}
	tos := map[int][]string{}
	contexts := map[int]string{}
	contextSubPaths := map[int]string{}
	dockerfiles := map[int]string{}
	for _, o := range overrides {
		i, ok := idx[o.Target]
		if !ok {
			return fmt.Errorf("--set target %q is not built", o.Target)
		}
		switch o.Field {
		case "destination":
			dests[i] = append(dests[i], o.Value)
		case "cache_from":
			froms[i] = append(froms[i], o.Value)
		case "cache_to":
			tos[i] = append(tos[i], o.Value)
		case "context":
			contexts[i] = o.Value
		case "context_sub_path":
			contextSubPaths[i] = o.Value
		case "dockerfile":
			dockerfiles[i] = o.Value
		default:
			key, ok := strings.CutPrefix(o.Field, "build_arg.")
			if !ok || key == "" {
				return fmt.Errorf("--set field %q is not supported", o.Field)
			}
			if targets[i].BuildArg == nil {
				targets[i].BuildArg = map[string]string{}
			}
			targets[i].BuildArg[key] = o.Value
		}
	}
	for i, d := range dests {
		targets[i].Destination = d
	}
	for i, f := range froms {
		targets[i].CacheFrom = f
	}
	for i, t := range tos {
		targets[i].CacheTo = t
	}
	for i, c := range contexts {
		targets[i].Context = c
	}
	for i, p := range contextSubPaths {
		targets[i].ContextSubPath = p
	}
	for i, df := range dockerfiles {
		targets[i].Dockerfile = df
	}
	return nil
}
