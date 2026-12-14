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
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"math/big"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

func stringFunc(fn func(string) (string, error)) function.Function {
	return function.New(&function.Spec{
		Params: []function.Parameter{{Name: "str", Type: cty.String}},
		Type:   function.StaticReturnType(cty.String),
		Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
			out, err := fn(args[0].AsString())
			if err != nil {
				return cty.UnknownVal(cty.String), err
			}
			return cty.StringVal(out), nil
		},
	})
}

func hashFunc(newHash func() hash.Hash) function.Function {
	return stringFunc(func(s string) (string, error) {
		h := newHash()
		h.Write([]byte(s))
		return hex.EncodeToString(h.Sum(nil)), nil
	})
}

var (
	md5Func    = hashFunc(md5.New)
	sha1Func   = hashFunc(sha1.New)
	sha256Func = hashFunc(sha256.New)
	sha512Func = hashFunc(sha512.New)

	base64EncodeFunc = stringFunc(func(s string) (string, error) { return base64.StdEncoding.EncodeToString([]byte(s)), nil })
	base64DecodeFunc = stringFunc(func(s string) (string, error) {
		decoded, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return "", fmt.Errorf("failed to decode base64 data %q", s)
		}
		if !utf8.Valid(decoded) {
			return "", errors.New("the result of decoding the provided string is not valid UTF-8")
		}
		return string(decoded), nil
	})
	urlEncodeFunc = stringFunc(func(s string) (string, error) { return url.QueryEscape(s), nil })

	basenameFunc = stringFunc(func(s string) (string, error) { return path.Base(s), nil })
	dirnameFunc  = stringFunc(func(s string) (string, error) { return path.Dir(s), nil })

	// Keeps [a-zA-Z0-9_-], everything else becomes an underscore.
	sanitizeFunc = stringFunc(func(s string) (string, error) {
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
				return r
			}
			return '_'
		}, s), nil
	})
)

var indexOfFunc = function.New(&function.Spec{
	Params: []function.Parameter{
		{Name: "list", Type: cty.DynamicPseudoType},
		{Name: "value", Type: cty.DynamicPseudoType},
	},
	Type: function.StaticReturnType(cty.Number),
	Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
		list := args[0]
		if !list.Type().IsListType() && !list.Type().IsTupleType() {
			return cty.NilVal, errors.New("argument must be a list or tuple")
		}
		if !list.IsKnown() {
			return cty.UnknownVal(cty.Number), nil
		}
		for it := list.ElementIterator(); it.Next(); {
			i, v := it.Element()
			eq, err := stdlib.Equal(v, args[1])
			if err != nil {
				return cty.NilVal, err
			}
			if !eq.IsKnown() {
				return cty.UnknownVal(cty.Number), nil
			}
			if eq.True() {
				return i, nil
			}
		}
		return cty.NilVal, errors.New("item not found")
	},
})

var uuidV5Func = function.New(&function.Spec{
	Params: []function.Parameter{
		{Name: "namespace", Type: cty.String},
		{Name: "name", Type: cty.String},
	},
	Type: function.StaticReturnType(cty.String),
	Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
		var namespace uuid.UUID
		ns := args[0].AsString()
		switch ns {
		case "dns":
			namespace = uuid.NameSpaceDNS
		case "url":
			namespace = uuid.NameSpaceURL
		case "oid":
			namespace = uuid.NameSpaceOID
		case "x500":
			namespace = uuid.NameSpaceX500
		default:
			parsed, err := uuid.Parse(ns)
			if err != nil {
				return cty.UnknownVal(cty.String), fmt.Errorf("uuidv5() doesn't support namespace %s (%w)", ns, err)
			}
			namespace = parsed
		}
		return cty.StringVal(uuid.NewSHA1(namespace, []byte(args[1].AsString())).String()), nil
	},
})

func unixTimestamp(v cty.Value) (time.Time, error) {
	ts, accuracy := v.AsBigFloat().Int64()
	if accuracy != big.Exact {
		return time.Time{}, errors.New("unix timestamp must be an integer")
	}
	return time.Unix(ts, 0).UTC(), nil
}

// Takes an RFC 3339 string or a unix timestamp. The format "X" gives the unix timestamp in seconds.
var formatTimestampFunc = function.New(&function.Spec{
	Params: []function.Parameter{
		{Name: "format", Type: cty.String},
		{Name: "time", Type: cty.DynamicPseudoType},
	},
	Type: function.StaticReturnType(cty.String),
	Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
		format := args[0].AsString()
		switch args[1].Type() {
		case cty.String:
			if format == "X" {
				t, err := time.Parse(time.RFC3339, args[1].AsString())
				if err != nil {
					return cty.DynamicVal, function.NewArgErrorf(1, "timestamp string must be RFC3339")
				}
				return cty.StringVal(strconv.FormatInt(t.Unix(), 10)), nil
			}
			return stdlib.FormatDateFunc.Call([]cty.Value{args[0], args[1]})
		case cty.Number:
			t, err := unixTimestamp(args[1])
			if err != nil {
				return cty.DynamicVal, function.NewArgError(1, err)
			}
			if format == "X" {
				return cty.StringVal(strconv.FormatInt(t.Unix(), 10)), nil
			}
			return stdlib.FormatDateFunc.Call([]cty.Value{args[0], cty.StringVal(t.Format(time.RFC3339))})
		default:
			return cty.DynamicVal, function.NewArgErrorf(1, "must be a string timestamp or a unix timestamp number")
		}
	},
})

var unixTimestampParseFunc = function.New(&function.Spec{
	Params: []function.Parameter{{Name: "unix_timestamp", Type: cty.Number}},
	Type: function.StaticReturnType(cty.Object(map[string]cty.Type{
		"year":         cty.Number,
		"year_day":     cty.Number,
		"day":          cty.Number,
		"month":        cty.Number,
		"month_name":   cty.String,
		"weekday":      cty.Number,
		"weekday_name": cty.String,
		"hour":         cty.Number,
		"minute":       cty.Number,
		"second":       cty.Number,
		"rfc3339":      cty.String,
		"iso_year":     cty.Number,
		"iso_week":     cty.Number,
	})),
	Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
		t, err := unixTimestamp(args[0])
		if err != nil {
			return cty.DynamicVal, function.NewArgError(0, err)
		}
		isoYear, isoWeek := t.ISOWeek()
		return cty.ObjectVal(map[string]cty.Value{
			"year":         cty.NumberIntVal(int64(t.Year())),
			"year_day":     cty.NumberIntVal(int64(t.YearDay())),
			"day":          cty.NumberIntVal(int64(t.Day())),
			"month":        cty.NumberIntVal(int64(t.Month())),
			"month_name":   cty.StringVal(t.Month().String()),
			"weekday":      cty.NumberIntVal(int64(t.Weekday())),
			"weekday_name": cty.StringVal(t.Weekday().String()),
			"hour":         cty.NumberIntVal(int64(t.Hour())),
			"minute":       cty.NumberIntVal(int64(t.Minute())),
			"second":       cty.NumberIntVal(int64(t.Second())),
			"rfc3339":      cty.StringVal(t.Format(time.RFC3339)),
			"iso_year":     cty.NumberIntVal(int64(isoYear)),
			"iso_week":     cty.NumberIntVal(int64(isoWeek)),
		}), nil
	},
})
