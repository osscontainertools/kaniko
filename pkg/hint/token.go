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

package hint

import (
	"math"
	"regexp"
	"strings"
)

// tokenFormat alternates credential formats, each capturing its random part in
// exactly one group, which must also pass minTokenEntropy. It runs on every log
// line, so the formats share a single pass.
var tokenFormat = regexp.MustCompile(strings.Join([]string{
	`\b[A-Za-z][A-Za-z0-9+.-]*://[^\s:/@]*:([^\s/@$][^\s/?#]*)@`,
	`-----BEGIN [A-Z ]*PRIVATE KEY-----([A-Za-z0-9+/=\s\\]{32,})-----END`,
	`gh[pousr]_([A-Za-z0-9]{36})\b`,
	`github_pat_([A-Za-z0-9_]{82})\b`,
	`glpat-([A-Za-z0-9_-]{20,})`,
	`npm_([A-Za-z0-9]{36})\b`,
	`pypi-AgE([A-Za-z0-9_-]{50,})`,
	`xox[bp]-([0-9A-Za-z-]{20,})`,
	`sk-ant-([A-Za-z0-9_-]{32,})`,
	`sk-proj-([A-Za-z0-9_-]{32,})`,
}, "|"))

const minTokenEntropy = 3.0

func shannonEntropy(s string) float64 {
	counts := map[rune]int{}
	for _, r := range s {
		counts[r]++
	}
	n := float64(len(s))
	h := 0.0
	for _, c := range counts {
		p := float64(c) / n
		h -= p * math.Log2(p)
	}
	return h
}

func tokenSecrets(s string) [][2]int {
	var spans [][2]int
	for _, m := range tokenFormat.FindAllStringSubmatchIndex(s, -1) {
		g := 2
		for m[g] < 0 {
			g += 2
		}
		// A URL match consumes its username, which can itself be a token.
		if g == 2 {
			for _, sp := range tokenSecrets(s[m[0]:m[2]]) {
				spans = append(spans, [2]int{m[0] + sp[0], m[0] + sp[1]})
			}
		}
		if shannonEntropy(s[m[g]:m[g+1]]) >= minTokenEntropy {
			spans = append(spans, [2]int{m[g], m[g+1]})
		}
	}
	return spans
}

func ContainsToken(s string) bool {
	return len(tokenSecrets(s)) > 0
}

func IsSecretValue(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "$") || strings.HasPrefix(s, "<") {
		return false
	}
	return ContainsToken(s) || (strings.ContainsAny(s, "0123456789") && shannonEntropy(s) >= minTokenEntropy)
}

func RedactTokens(s string) string {
	spans := tokenSecrets(s)
	if len(spans) == 0 {
		return s
	}
	var b strings.Builder
	last := 0
	for _, sp := range spans {
		b.WriteString(s[last:sp[0]])
		b.WriteString("***")
		last = sp[1]
	}
	b.WriteString(s[last:])
	return b.String()
}
