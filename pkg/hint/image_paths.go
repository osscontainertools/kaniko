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
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
)

type imagePath struct {
	kind        byte
	link        string
	interpreter string
}

func ReportImagePaths(image v1.Image) error {
	r := mutate.Extract(image)
	defer r.Close()
	tr := tar.NewReader(r)
	entries := map[string]imagePath{"/": {kind: tar.TypeDir}}
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("reading image filesystem: %w", err)
		}
		name := path.Join("/", hdr.Name)
		entry := imagePath{kind: hdr.Typeflag, link: hdr.Linkname}
		if hdr.Typeflag == tar.TypeReg && hdr.Mode&0o111 != 0 {
			entry.interpreter, err = imageShebang(tr)
			if err != nil {
				return fmt.Errorf("reading %s: %w", name, err)
			}
		}
		entries[name] = entry
		for dir := path.Dir(name); dir != "/"; dir = path.Dir(dir) {
			_, ok := entries[dir]
			if ok {
				break
			}
			entries[dir] = imagePath{kind: tar.TypeDir}
		}
	}
	_, err := io.Copy(io.Discard, r)
	if err != nil {
		return fmt.Errorf("reading image filesystem: %w", err)
	}

	for _, name := range slices.Sorted(maps.Keys(entries)) {
		entry := entries[name]
		if entry.kind == tar.TypeSymlink {
			missing, dynamic := resolveImagePath(entries, name)
			if missing != "" && !dynamic {
				Report(DanglingSymlink, "%s points to %s, which does not resolve in the final image, copy its target or recreate the symlink", name, entry.link)
			}
		}
		if entry.interpreter != "" {
			missing, dynamic := resolveImagePath(entries, entry.interpreter)
			if missing != "" && !dynamic {
				Report(BrokenShebang, "%s names interpreter %s, which does not resolve in the final image, install the interpreter or recreate the script at its final path", name, entry.interpreter)
			}
		}
	}
	return nil
}

func imageShebang(r io.Reader) (string, error) {
	var buf [256]byte
	n, err := io.ReadFull(r, buf[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	line := buf[:n]
	if !bytes.HasPrefix(line, []byte("#!")) {
		return "", nil
	}
	line = bytes.TrimLeft(line[2:], " \t")
	end := bytes.IndexAny(line, " \t\n")
	if end < 0 {
		if n == len(buf) {
			return "", nil
		}
		end = len(line)
	}
	interpreter := string(line[:end])
	if !strings.HasPrefix(interpreter, "/") {
		return "", nil
	}
	return interpreter, nil
}

func resolveImagePath(entries map[string]imagePath, name string) (string, bool) {
	if runtimeImagePath(name) {
		return "", true
	}
	parts := strings.Split(name, "/")
	current := "/"
	links := 0
	for len(parts) > 0 {
		part := parts[0]
		parts = parts[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			current = path.Dir(current)
			continue
		}
		current = path.Join(current, part)
		if runtimeImagePath(current) {
			return "", true
		}
		entry, ok := entries[current]
		if !ok {
			return current, false
		}
		if entry.kind == tar.TypeSymlink {
			links++
			if links > 40 {
				return current, false
			}
			if runtimeImagePath(entry.link) {
				return "", true
			}
			if strings.HasPrefix(entry.link, "/") {
				current = "/"
			} else {
				current = path.Dir(current)
			}
			parts = append(strings.Split(entry.link, "/"), parts...)
		} else if len(parts) > 0 && entry.kind != tar.TypeDir {
			return current, false
		}
	}
	return "", false
}

func runtimeImagePath(name string) bool {
	for _, dir := range []string{"/dev", "/proc", "/sys", "/run", "/var/run"} {
		if name == dir || strings.HasPrefix(name, dir+"/") {
			return true
		}
	}
	return false
}
