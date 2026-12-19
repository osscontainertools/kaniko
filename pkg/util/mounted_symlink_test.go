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

package util

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWouldTouchIgnoredUnreadableSourceWithoutIgnoredDescendants(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores mode 000 directory permissions")
	}

	root := t.TempDir()
	src := filepath.Join(root, "src")
	locked := filepath.Join(src, "locked")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	origIgnoreList := ignorelist
	t.Cleanup(func() { ignorelist = origIgnoreList })

	ignorelist = []IgnoreListEntry{{Path: filepath.Join(root, "unrelated"), PrefixMatchOnly: false}}
	dstClean := filepath.Join(root, "relocated")
	hit, err := wouldTouchIgnored(src, dstClean)
	if err != nil {
		t.Fatalf("wouldTouchIgnored(clean dst) returned error: %v", err)
	}
	if hit {
		t.Fatalf("wouldTouchIgnored(clean dst) = true, want false")
	}

	// Verify ignored descendant detection when destination subtree holds an ignored path.
	srcWritable := filepath.Join(root, "src-writable")
	if err := os.MkdirAll(filepath.Join(srcWritable, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	dstWithIgnored := filepath.Join(root, "relocated-ignored")
	ignorelist = []IgnoreListEntry{{Path: filepath.Join(dstWithIgnored, "sub"), PrefixMatchOnly: false}}
	hit, err = wouldTouchIgnored(srcWritable, dstWithIgnored)
	if err != nil {
		t.Fatalf("wouldTouchIgnored(ignored descendant) returned error: %v", err)
	}
	if !hit {
		t.Fatalf("wouldTouchIgnored(ignored descendant) = false, want true")
	}
}
