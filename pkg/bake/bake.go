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
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/ext/tryfunc"
	"github.com/hashicorp/hcl/v2/ext/typeexpr"
	"github.com/hashicorp/hcl/v2/gohcl"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
	"github.com/zclconf/go-cty/cty/function"
	"github.com/zclconf/go-cty/cty/function/stdlib"

	"github.com/osscontainertools/kaniko/pkg/config"
)

type Target struct {
	Name            string            `hcl:"name,label"`
	Context         string            `hcl:"context,optional"`
	ContextSubPath  string            `hcl:"context_sub_path,optional"`
	Dockerfile      string            `hcl:"dockerfile,optional"`
	Target          string            `hcl:"target,optional"`
	Destination     []string          `hcl:"destination,optional"`
	CacheFrom       []string          `hcl:"cache_from,optional"`
	CacheTo         []string          `hcl:"cache_to,optional"`
	BuildArg        map[string]string `hcl:"build_arg,optional"`
	StructureConfig string            `hcl:"structure_config,optional"`
	// The label of the block, which differs from Name for a matrix instance.
	Block string
}

type Variable struct {
	Name      string         `hcl:"name,label"`
	Default   hcl.Expression `hcl:"default,optional"`
	DeclRange hcl.Range      `hcl:",def_range"`
}

type Bakefile struct {
	Targets map[string]Target
	Groups  map[string][]string
}

type ResolvedTarget struct {
	ID              string            `json:"-"`
	Context         string            `json:"context,omitempty"`
	ContextSubPath  string            `json:"context_sub_path,omitempty"`
	Dockerfile      string            `json:"dockerfile,omitempty"`
	Stage           string            `json:"target,omitempty"`
	Destination     []string          `json:"destination,omitempty"`
	CacheFrom       []string          `json:"cache_from,omitempty"`
	CacheTo         []string          `json:"cache_to,omitempty"`
	BuildArg        map[string]string `json:"build_arg,omitempty"`
	StructureConfig string            `json:"structure_config,omitempty"`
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
	diags = checkBlocks(body)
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
	groups, rest, diags := declared.Remain.PartialContent(&hcl.BodySchema{
		Blocks: []hcl.BlockHeaderSchema{{Type: "group", LabelNames: []string{"name"}}},
	})
	if diags.HasErrors() {
		return nil, diags
	}
	content, diags := rest.Content(&hcl.BodySchema{
		Blocks: []hcl.BlockHeaderSchema{{Type: "target", LabelNames: []string{"name"}}},
	})
	if diags.HasErrors() {
		return nil, diags
	}
	if len(content.Blocks) == 0 {
		return nil, fmt.Errorf("%s: bakefile defines no targets", path)
	}
	ctx := &hcl.EvalContext{Variables: values, Functions: functions}
	b := &Bakefile{Targets: map[string]Target{}, Groups: map[string][]string{}}
	for _, block := range groups.Blocks {
		var group struct {
			Targets []string `hcl:"targets"`
		}
		diags = gohcl.DecodeBody(block.Body, ctx, &group)
		if diags.HasErrors() {
			return nil, diags
		}
		b.Groups[block.Labels[0]] = group.Targets
	}
	labels := map[string]bool{}
	for _, block := range content.Blocks {
		labels[block.Labels[0]] = true
	}
	for _, block := range content.Blocks {
		label := block.Labels[0]
		header, body, diags := block.Body.PartialContent(&hcl.BodySchema{
			Attributes: []hcl.AttributeSchema{{Name: "matrix"}, {Name: "name"}},
		})
		if diags.HasErrors() {
			return nil, diags
		}
		matrix, isMatrix := header.Attributes["matrix"]
		name, named := header.Attributes["name"]
		instances := []*hcl.EvalContext{ctx}
		switch {
		case isMatrix && !named:
			return nil, hcl.Diagnostics{{
				Severity: hcl.DiagError,
				Summary:  "Missing name",
				Detail:   fmt.Sprintf("Target %q has a matrix, so it needs a name for each instance.", label),
				Subject:  matrix.Range.Ptr(),
			}}
		case named && !isMatrix:
			return nil, hcl.Diagnostics{{
				Severity: hcl.DiagError,
				Summary:  "Unsupported argument",
				Detail:   fmt.Sprintf("Target %q has a name but no matrix.", label),
				Subject:  name.Range.Ptr(),
			}}
		case isMatrix:
			instances, diags = matrixContexts(ctx, matrix.Expr)
			if diags.HasErrors() {
				return nil, diags
			}
		}
		for _, instance := range instances {
			var t Target
			diags = gohcl.DecodeBody(body, instance, &t)
			if diags.HasErrors() {
				return nil, diags
			}
			t.Name = label
			t.Block = label
			if t.Target == "" && !config.FF.BakeDefaultLastStage {
				t.Target = label
			}
			if named {
				diags = gohcl.DecodeExpression(name.Expr, instance, &t.Name)
				if diags.HasErrors() {
					return nil, diags
				}
			}
			_, dup := b.Targets[t.Name]
			if dup || (t.Name != label && labels[t.Name]) {
				return nil, hcl.Diagnostics{{
					Severity: hcl.DiagError,
					Summary:  "Duplicate target",
					Detail:   fmt.Sprintf("%q is defined more than once.", t.Name),
					Subject:  block.DefRange.Ptr(),
				}}
			}
			b.Targets[t.Name] = t
		}
	}
	for _, block := range groups.Blocks {
		label := block.Labels[0]
		for _, t := range b.Targets {
			if t.Name == label || t.Block == label {
				return nil, hcl.Diagnostics{{
					Severity: hcl.DiagError,
					Summary:  "Duplicate name",
					Detail:   fmt.Sprintf("%q names both a group and a target.", label),
					Subject:  block.DefRange.Ptr(),
				}}
			}
		}
	}
	return b, nil
}

// Every combination of the matrix values, each bound to its key as a variable.
func matrixContexts(ctx *hcl.EvalContext, expr hcl.Expression) ([]*hcl.EvalContext, hcl.Diagnostics) {
	value, diags := expr.Value(ctx)
	if diags.HasErrors() {
		return nil, diags
	}
	invalid := func(detail string) hcl.Diagnostics {
		return hcl.Diagnostics{{
			Severity: hcl.DiagError,
			Summary:  "Invalid matrix",
			Detail:   detail,
			Subject:  expr.Range().Ptr(),
		}}
	}
	if !value.Type().IsMapType() && !value.Type().IsObjectType() {
		return nil, invalid("A matrix must be a map of lists.")
	}
	if value.IsNull() || !value.IsKnown() {
		return nil, invalid("A matrix must not be null.")
	}
	matrix := value.AsValueMap()
	combinations := []map[string]cty.Value{{}}
	for _, key := range slices.Sorted(maps.Keys(matrix)) {
		list := matrix[key]
		if !list.Type().IsListType() && !list.Type().IsTupleType() && !list.Type().IsSetType() {
			return nil, invalid(fmt.Sprintf("The matrix value %q must be a list.", key))
		}
		if list.IsNull() || !list.IsKnown() {
			return nil, invalid(fmt.Sprintf("The matrix value %q must not be null.", key))
		}
		if list.LengthInt() == 0 {
			return nil, invalid(fmt.Sprintf("The matrix value %q is empty.", key))
		}
		next := make([]map[string]cty.Value, 0, len(combinations)*list.LengthInt())
		for _, combination := range combinations {
			for _, v := range list.AsValueSlice() {
				extended := maps.Clone(combination)
				extended[key] = v
				next = append(next, extended)
			}
		}
		combinations = next
	}
	contexts := make([]*hcl.EvalContext, 0, len(combinations))
	for _, combination := range combinations {
		child := ctx.NewChild()
		child.Variables = combination
		contexts = append(contexts, child)
	}
	return contexts, nil
}

// A variable is referenced by its bare name, as in docker-bake.hcl. An override takes
// the type of the default.
func resolveVariables(declared []Variable, overrides map[string]string) (map[string]cty.Value, error) {
	byName := make(map[string]Variable, len(declared))
	for _, v := range declared {
		byName[v.Name] = v
	}
	for _, name := range slices.Sorted(maps.Keys(overrides)) {
		_, known := byName[name]
		if !known {
			return nil, fmt.Errorf("--var %q names no variable in the bakefile", name)
		}
	}

	values := make(map[string]cty.Value, len(byName))
	pending := declared
	for len(pending) > 0 {
		var waiting []Variable
		for _, v := range pending {
			ready := true
			for _, traversal := range v.Default.Variables() {
				_, isVariable := byName[traversal.RootName()]
				_, done := values[traversal.RootName()]
				ready = ready && (!isVariable || done)
			}
			if ready {
				value, diags := v.Default.Value(&hcl.EvalContext{Variables: values, Functions: functions})
				if diags.HasErrors() {
					return nil, diags
				}
				if value.IsNull() {
					value = cty.StringVal("")
				}
				override, overridden := overrides[v.Name]
				source := "--var"
				if !overridden && config.FF.BakeEnvVars {
					override, overridden = os.LookupEnv(v.Name)
					source = "environment variable"
				}
				if overridden && !value.Type().IsPrimitiveType() {
					return nil, hcl.Diagnostics{{
						Severity: hcl.DiagError,
						Summary:  "Invalid variable override",
						Detail:   fmt.Sprintf("%s cannot set %q, its default is a %s.", source, v.Name, value.Type().FriendlyName()),
						Subject:  v.DeclRange.Ptr(),
					}}
				}
				if overridden {
					converted, err := convert.Convert(cty.StringVal(override), value.Type())
					if err != nil {
						// environment values may be secrets, so only --var values are printed
						shown := v.Name
						if source == "--var" {
							shown = fmt.Sprintf("%s=%q", v.Name, override)
						}
						return nil, hcl.Diagnostics{{
							Severity: hcl.DiagError,
							Summary:  "Invalid variable override",
							Detail:   fmt.Sprintf("%s %s is not a %s like the default: %s.", source, shown, value.Type().FriendlyName(), err),
							Subject:  v.DeclRange.Ptr(),
						}}
					}
					value = converted
				}
				values[v.Name] = value
			} else {
				waiting = append(waiting, v)
			}
		}
		if len(waiting) == len(pending) {
			names := make([]string, 0, len(waiting))
			for _, v := range waiting {
				names = append(names, v.Name)
			}
			return nil, hcl.Diagnostics{{
				Severity: hcl.DiagError,
				Summary:  "Variable cycle",
				Detail:   fmt.Sprintf("The defaults of %s form a cycle or depend on one.", strings.Join(names, ", ")),
				Subject:  waiting[0].DeclRange.Ptr(),
			}}
		}
		pending = waiting
	}
	return values, nil
}

// The deterministic functions of a docker-bake.hcl, under the same names.
var functions = map[string]function.Function{
	"absolute":               stdlib.AbsoluteFunc,
	"add":                    stdlib.AddFunc,
	"and":                    stdlib.AndFunc,
	"base64decode":           base64DecodeFunc,
	"base64encode":           base64EncodeFunc,
	"basename":               basenameFunc,
	"byteslen":               stdlib.BytesLenFunc,
	"bytesslice":             stdlib.BytesSliceFunc,
	"can":                    tryfunc.CanFunc,
	"ceil":                   stdlib.CeilFunc,
	"chomp":                  stdlib.ChompFunc,
	"chunklist":              stdlib.ChunklistFunc,
	"coalesce":               stdlib.CoalesceFunc,
	"coalescelist":           stdlib.CoalesceListFunc,
	"compact":                stdlib.CompactFunc,
	"concat":                 stdlib.ConcatFunc,
	"contains":               stdlib.ContainsFunc,
	"convert":                typeexpr.ConvertFunc,
	"csvdecode":              stdlib.CSVDecodeFunc,
	"dirname":                dirnameFunc,
	"distinct":               stdlib.DistinctFunc,
	"divide":                 stdlib.DivideFunc,
	"element":                stdlib.ElementFunc,
	"equal":                  stdlib.EqualFunc,
	"flatten":                stdlib.FlattenFunc,
	"floor":                  stdlib.FloorFunc,
	"format":                 stdlib.FormatFunc,
	"formatdate":             stdlib.FormatDateFunc,
	"formatlist":             stdlib.FormatListFunc,
	"formattimestamp":        formatTimestampFunc,
	"greaterthan":            stdlib.GreaterThanFunc,
	"greaterthanorequalto":   stdlib.GreaterThanOrEqualToFunc,
	"hasindex":               stdlib.HasIndexFunc,
	"indent":                 stdlib.IndentFunc,
	"index":                  stdlib.IndexFunc,
	"indexof":                indexOfFunc,
	"int":                    stdlib.IntFunc,
	"join":                   stdlib.JoinFunc,
	"jsondecode":             stdlib.JSONDecodeFunc,
	"jsonencode":             stdlib.JSONEncodeFunc,
	"keys":                   stdlib.KeysFunc,
	"length":                 stdlib.LengthFunc,
	"lessthan":               stdlib.LessThanFunc,
	"lessthanorequalto":      stdlib.LessThanOrEqualToFunc,
	"log":                    stdlib.LogFunc,
	"lookup":                 stdlib.LookupFunc,
	"lower":                  stdlib.LowerFunc,
	"max":                    stdlib.MaxFunc,
	"md5":                    md5Func,
	"merge":                  stdlib.MergeFunc,
	"min":                    stdlib.MinFunc,
	"modulo":                 stdlib.ModuloFunc,
	"multiply":               stdlib.MultiplyFunc,
	"negate":                 stdlib.NegateFunc,
	"not":                    stdlib.NotFunc,
	"notequal":               stdlib.NotEqualFunc,
	"or":                     stdlib.OrFunc,
	"parseint":               stdlib.ParseIntFunc,
	"pow":                    stdlib.PowFunc,
	"range":                  stdlib.RangeFunc,
	"regex_replace":          stdlib.RegexReplaceFunc,
	"regex":                  stdlib.RegexFunc,
	"regexall":               stdlib.RegexAllFunc,
	"replace":                stdlib.ReplaceFunc,
	"reverse":                stdlib.ReverseFunc,
	"reverselist":            stdlib.ReverseListFunc,
	"sanitize":               sanitizeFunc,
	"sethaselement":          stdlib.SetHasElementFunc,
	"setintersection":        stdlib.SetIntersectionFunc,
	"setproduct":             stdlib.SetProductFunc,
	"setsubtract":            stdlib.SetSubtractFunc,
	"setsymmetricdifference": stdlib.SetSymmetricDifferenceFunc,
	"setunion":               stdlib.SetUnionFunc,
	"sha1":                   sha1Func,
	"sha256":                 sha256Func,
	"sha512":                 sha512Func,
	"signum":                 stdlib.SignumFunc,
	"slice":                  stdlib.SliceFunc,
	"sort":                   stdlib.SortFunc,
	"split":                  stdlib.SplitFunc,
	"strlen":                 stdlib.StrlenFunc,
	"substr":                 stdlib.SubstrFunc,
	"subtract":               stdlib.SubtractFunc,
	"timeadd":                stdlib.TimeAddFunc,
	"title":                  stdlib.TitleFunc,
	"trim":                   stdlib.TrimFunc,
	"trimprefix":             stdlib.TrimPrefixFunc,
	"trimspace":              stdlib.TrimSpaceFunc,
	"trimsuffix":             stdlib.TrimSuffixFunc,
	"try":                    tryfunc.TryFunc,
	"unixtimestampparse":     unixTimestampParseFunc,
	"upper":                  stdlib.UpperFunc,
	"urlencode":              urlEncodeFunc,
	"uuidv5":                 uuidV5Func,
	"values":                 stdlib.ValuesFunc,
	"zipmap":                 stdlib.ZipmapFunc,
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

func checkBlocks(body *hclsyntax.Body) hcl.Diagnostics {
	var diags hcl.Diagnostics
	seen := map[string]hcl.Range{}
	for _, block := range body.Blocks {
		if len(block.Labels) != 1 {
			continue
		}
		name := block.Labels[0]
		key := block.Type + " " + name
		prev, dup := seen[key]
		if dup {
			diags = append(diags, &hcl.Diagnostic{
				Severity: hcl.DiagError,
				Summary:  "Duplicate " + block.Type,
				Detail:   fmt.Sprintf("%q is already defined at %s.", name, prev),
				Subject:  block.DefRange().Ptr(),
			})
		}
		seen[key] = block.DefRange()
		if block.Type == "target" {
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
		// A relative dockerfile or structure config in a remote context is joined once the context is unpacked.
		if t.Dockerfile != "" && t.Context != "" && !filepath.IsAbs(t.Dockerfile) && !strings.Contains(t.Dockerfile, "://") && !remote {
			t.Dockerfile = filepath.Join(t.Context, t.Dockerfile)
		}
		if t.StructureConfig != "" && t.Context != "" && !filepath.IsAbs(t.StructureConfig) && !remote {
			t.StructureConfig = filepath.Join(t.Context, t.StructureConfig)
		}
	}
	return targets, nil
}

func (b *Bakefile) Resolve(selected []string) ([]ResolvedTarget, error) {
	pending := slices.Sorted(maps.Keys(b.Targets))
	_, hasDefault := b.Groups["default"]
	switch {
	case len(selected) > 0:
		pending = slices.Clone(selected)
	case hasDefault:
		pending = []string{"default"}
	}
	var ids []string
	expanded := map[string]bool{}
	for len(pending) > 0 {
		id := pending[0]
		pending = pending[1:]
		members, isGroup := b.Groups[id]
		switch {
		case isGroup && expanded[id]:
		case isGroup:
			expanded[id] = true
			pending = append(slices.Clone(members), pending...)
		default:
			var instances []string
			for _, name := range slices.Sorted(maps.Keys(b.Targets)) {
				if name == id || b.Targets[name].Block == id {
					instances = append(instances, name)
				}
			}
			if len(instances) == 0 {
				instances = []string{id}
			}
			for _, instance := range instances {
				if !slices.Contains(ids, instance) {
					ids = append(ids, instance)
				}
			}
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("no targets selected")
	}

	resolved := make([]ResolvedTarget, 0, len(ids))
	for _, id := range ids {
		t, ok := b.Targets[id]
		if !ok {
			return nil, fmt.Errorf("unknown target %q", id)
		}
		resolved = append(resolved, ResolvedTarget{
			ID:              id,
			Context:         t.Context,
			ContextSubPath:  t.ContextSubPath,
			Dockerfile:      t.Dockerfile,
			Stage:           t.Target,
			Destination:     t.Destination,
			CacheFrom:       t.CacheFrom,
			CacheTo:         t.CacheTo,
			BuildArg:        maps.Clone(t.BuildArg),
			StructureConfig: t.StructureConfig,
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
	structureConfigs := map[int]string{}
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
		case "structure_config":
			structureConfigs[i] = o.Value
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
	for i, sc := range structureConfigs {
		targets[i].StructureConfig = sc
	}
	return nil
}
