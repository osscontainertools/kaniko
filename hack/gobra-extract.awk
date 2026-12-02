# Copyright 2026 OSS Container Tools
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Prints a Go file with only the code between "// gobra start" and "// gobra end", the package
# clause and the imports that code uses. Every other line is blanked, so line numbers match the
# source. Pass the file twice: the first pass collects the region text.
#
# Runtime assertions are blanked too, as assert is a Gobra keyword. Dropping a call that only
# panics leaves more paths to prove, so the proof still covers the code with them.
#
# Usage: awk -f hack/gobra-extract.awk f.go f.go

FNR == NR {
	if ($0 == "// gobra start") region = 1
	if (region && $0 !~ /^[ \t]*assert\./) body = body $0 "\n"
	if ($0 == "// gobra end") region = 0
	next
}

/^package / { print; next }
/^import \($/ { imports = 1; print; next }
imports && /^\)$/ { imports = 0; print; next }
imports && NF {
	name = $1
	if (name ~ /^"/) {
		name = $NF
		gsub(/"/, "", name)
		sub(/.*\//, "", name)
		sub(/^go-/, "", name)
		sub(/-go$/, "", name)
	}
	print (body ~ ("(^|[^A-Za-z0-9_.])" name "\\.") ? $0 : "")
	next
}
$0 == "// gobra start" { region = 1 }
{ print (region && $0 !~ /^[ \t]*assert\./ ? $0 : "") }
$0 == "// gobra end" { region = 0 }
