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

package executor

import (
	"archive/tar"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/moby/sys/user"
	"github.com/osscontainertools/kaniko/pkg/hint"
)

const maxAccountFileSize = 10 << 20

func namedAccounts(spec string) (string, string) {
	name, group, _ := strings.Cut(spec, ":")
	if name != "" {
		_, err := strconv.Atoi(name)
		if err == nil || errors.Is(err, strconv.ErrRange) || !hint.Enabled(hint.UserUnknown) {
			name = ""
		}
	}
	if group != "" {
		_, err := strconv.Atoi(group)
		if err == nil || errors.Is(err, strconv.ErrRange) || !hint.Enabled(hint.GroupUnknown) {
			group = ""
		}
	}
	return name, group
}

type accountLink struct {
	target string
	hard   bool
}

type accountImage struct {
	v1.Image
}

func (i accountImage) Layers() ([]v1.Layer, error) {
	layers, err := i.Image.Layers()
	if err != nil {
		return nil, err
	}
	wrapped := make([]v1.Layer, len(layers))
	for n, layer := range layers {
		wrapped[n] = accountLayer{Layer: layer}
	}
	return wrapped, nil
}

type accountLayer struct {
	v1.Layer
}

func (l accountLayer) Uncompressed() (io.ReadCloser, error) {
	source, err := l.Layer.Uncompressed()
	if err != nil {
		return nil, err
	}
	reader, writer := io.Pipe()
	go func() {
		err := writeAccountLayer(source, writer)
		err = errors.Join(err, source.Close())
		_ = writer.CloseWithError(err)
	}()
	return reader, nil
}

func writeAccountLayer(source io.Reader, dest io.Writer) error {
	reader := tar.NewReader(source)
	writer := tar.NewWriter(dest)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		// Encode targets as absolute paths so mutate.Extract retains root-clamped links.
		// readAccountFiles decodes them before resolving paths inside the image.
		if header.Typeflag == tar.TypeSymlink || header.Typeflag == tar.TypeLink {
			header.Linkname = "/" + base64.RawURLEncoding.EncodeToString([]byte(header.Linkname))
		}
		header.Format = tar.FormatPAX
		err = writer.WriteHeader(header)
		if err != nil {
			return err
		}
		_, err = io.Copy(writer, reader)
		if err != nil {
			return err
		}
	}
	_, err := io.Copy(io.Discard, source)
	if err != nil {
		return err
	}
	return writer.Close()
}

func reportAccountHints(image v1.Image, name, group string) error {
	wanted := map[string]bool{}
	if name != "" {
		wanted["/etc/passwd"] = true
	}
	if group != "" {
		wanted["/etc/group"] = true
	}
	files, links, err := readAccountFiles(image, wanted, true)
	if err != nil {
		return err
	}
	resolved := make(map[string]string, len(wanted))
	follow := map[string]bool{}
	for file := range wanted {
		target, hardlink, err := resolveAccountPath(file, links)
		if err != nil {
			return err
		}
		if hardlink != "" {
			data, err := readHardlinkedAccount(image, hardlink, target, 0)
			if err != nil {
				return err
			}
			files[file] = data
			resolved[file] = file
			continue
		}
		resolved[file] = target
		if target != file && !wanted[target] {
			follow[target] = true
		}
	}
	if len(follow) > 0 {
		linked, _, err := readAccountFiles(image, follow, false)
		if err != nil {
			return err
		}
		maps.Copy(files, linked)
	}
	if name != "" {
		users, err := user.ParsePasswdFilter(bytes.NewReader(files[resolved["/etc/passwd"]]), func(u user.User) bool {
			return u.Name == name
		})
		if err != nil {
			return fmt.Errorf("reading /etc/passwd: %w", err)
		}
		if len(users) == 0 {
			hint.Report(hint.UserUnknown, "user %q is not in the final /etc/passwd, create it in the image or use a numeric UID", name)
		}
	}
	if group != "" {
		groups, err := user.ParseGroupFilter(bytes.NewReader(files[resolved["/etc/group"]]), func(g user.Group) bool {
			return g.Name == group
		})
		if err != nil {
			return fmt.Errorf("reading /etc/group: %w", err)
		}
		if len(groups) == 0 {
			hint.Report(hint.GroupUnknown, "group %q is not in the final /etc/group, create it in the image or use a numeric GID", group)
		}
	}
	return nil
}

func readAccountFiles(image v1.Image, wanted map[string]bool, collectLinks bool) (map[string][]byte, map[string]accountLink, error) {
	files := map[string][]byte{}
	links := map[string]accountLink{}
	stream := mutate.Extract(accountImage{Image: image})
	defer stream.Close()
	reader := tar.NewReader(stream)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("reading image filesystem: %w", err)
		}
		name := path.Join("/", header.Name)
		if collectLinks && (header.Typeflag == tar.TypeSymlink || header.Typeflag == tar.TypeLink) {
			target, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(header.Linkname, "/"))
			if err != nil {
				return nil, nil, fmt.Errorf("reading link %s: %w", name, err)
			}
			links[name] = accountLink{target: string(target), hard: header.Typeflag == tar.TypeLink}
		}
		if wanted[name] {
			switch header.Typeflag {
			case tar.TypeReg:
				if header.Size > maxAccountFileSize {
					return nil, nil, fmt.Errorf("%s exceeds %d bytes", name, maxAccountFileSize)
				}
				data, err := io.ReadAll(reader)
				if err != nil {
					return nil, nil, fmt.Errorf("reading %s: %w", name, err)
				}
				files[name] = data
			case tar.TypeSymlink, tar.TypeLink:
			default:
				return nil, nil, fmt.Errorf("%s is not a regular file", name)
			}
		}
	}
	// The tar terminator can precede an extraction error returned by the pipe.
	_, err := io.Copy(io.Discard, stream)
	if err != nil {
		return nil, nil, fmt.Errorf("reading image filesystem: %w", err)
	}
	return files, links, nil
}

func resolveAccountPath(name string, links map[string]accountLink) (string, string, error) {
	parts := strings.Split(name, "/")
	var resolved []string
	followed := 0
	for len(parts) > 0 {
		part := parts[0]
		parts = parts[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(resolved) > 0 {
				resolved = resolved[:len(resolved)-1]
			}
			continue
		}
		resolved = append(resolved, part)
		current := "/" + strings.Join(resolved, "/")
		link, ok := links[current]
		if !ok {
			continue
		}
		if link.hard {
			if len(parts) > 0 {
				return "", "", fmt.Errorf("hardlink %s is not a directory", current)
			}
			return path.Join("/", link.target), current, nil
		}
		followed++
		if followed > 255 {
			return "", "", fmt.Errorf("too many links resolving %s", name)
		}
		resolved = resolved[:len(resolved)-1]
		if path.IsAbs(link.target) {
			resolved = nil
		}
		parts = append(strings.Split(link.target, "/"), parts...)
	}
	return "/" + strings.Join(resolved, "/"), "", nil
}

func readHardlinkedAccount(image v1.Image, link, target string, depth int) ([]byte, error) {
	if depth >= 255 {
		return nil, fmt.Errorf("too many hardlinks resolving %s", link)
	}
	layers, err := image.Layers()
	if err != nil {
		return nil, fmt.Errorf("reading image layers: %w", err)
	}
	for i, layer := range slices.Backward(layers) {
		found, err := layerHasAccountHardlink(layer, link, target)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		// A hardlink keeps its inode when a later layer removes its original target.
		historical, err := mutate.AppendLayers(empty.Image, layers[:i+1]...)
		if err != nil {
			return nil, fmt.Errorf("reading hardlink %s: %w", link, err)
		}
		files, links, err := readAccountFiles(historical, map[string]bool{target: true}, true)
		if err != nil {
			return nil, err
		}
		resolved, nextLink, err := resolveAccountPath(target, links)
		if err != nil {
			return nil, err
		}
		if nextLink != "" {
			return readHardlinkedAccount(historical, nextLink, resolved, depth+1)
		}
		if resolved != target {
			files, _, err = readAccountFiles(historical, map[string]bool{resolved: true}, false)
			if err != nil {
				return nil, err
			}
		}
		data, ok := files[resolved]
		if !ok {
			return nil, fmt.Errorf("cannot find target %s of hardlink %s", resolved, link)
		}
		return data, nil
	}
	return nil, fmt.Errorf("cannot find image layer for hardlink %s", link)
}

func layerHasAccountHardlink(layer v1.Layer, link, target string) (bool, error) {
	stream, err := layer.Uncompressed()
	if err != nil {
		return false, fmt.Errorf("reading hardlink layer: %w", err)
	}
	defer stream.Close()
	reader := tar.NewReader(stream)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return false, fmt.Errorf("reading hardlink layer: %w", err)
		}
		if path.Join("/", header.Name) == link && header.Typeflag == tar.TypeLink && path.Join("/", header.Linkname) == target {
			return true, nil
		}
	}
	return false, nil
}
