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
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	securejoin "github.com/cyphar/filepath-securejoin"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/util"
)

const maxSymlinkHops = 40

type fileEntry struct {
	exists  bool
	mode    os.FileMode
	uid     int
	gid     int
	content []byte
	err     error
}

func inspectFiles(img v1.Image, rootDir string, unpacked bool, requests map[string]bool) (map[string]fileEntry, error) {
	if !unpacked {
		return inspectImageLayers(img, requests)
	}

	results := make(map[string]fileEntry, len(requests))
	layerReqs := make(map[string]bool)
	checkKanikoDir := rootDir == config.RootDir
	kanikoDir := filepath.Clean(config.KanikoDir)

	for cleanPath, needContent := range requests {
		joined := filepath.Join(rootDir, cleanPath)
		// Direct queries inside kanikoDir are absent from the built image; symlinks
		// resolving into kanikoDir are rejected as errors below.
		if checkKanikoDir && hasPathPrefix(joined, kanikoDir) {
			results[cleanPath] = fileEntry{exists: false}
			continue
		}
		if checkKanikoDir && util.CheckIgnoreList(joined) {
			layerReqs[cleanPath] = needContent
			continue
		}
		entry, fallback := inspectRootFSFile(rootDir, kanikoDir, checkKanikoDir, cleanPath, needContent)
		if fallback {
			layerReqs[cleanPath] = needContent
			continue
		}
		results[cleanPath] = entry
	}

	if len(layerReqs) == 0 {
		return results, nil
	}

	layerResults, err := inspectImageLayers(img, layerReqs)
	if err != nil {
		return nil, err
	}
	maps.Copy(results, layerResults)
	return results, nil
}

func inspectRootFSFile(rootDir, kanikoDir string, checkKanikoDir bool, cleanPath string, needContent bool) (fileEntry, bool) {
	resolved, err := securejoin.SecureJoin(rootDir, cleanPath)
	if err != nil {
		return fileEntry{err: fmt.Errorf("resolving %s: %w", cleanPath, err)}, false
	}
	if checkKanikoDir && hasPathPrefix(resolved, kanikoDir) {
		return fileEntry{err: fmt.Errorf("path %s resolves into the kaniko directory", cleanPath)}, false
	}
	if checkKanikoDir && util.CheckIgnoreList(resolved) {
		return fileEntry{}, true
	}

	fi, err := fs.Stat(util.FSys, resolved)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return fileEntry{exists: false}, false
		}
		return fileEntry{err: fmt.Errorf("stat %s: %w", cleanPath, err)}, false
	}

	uid, gid := statOwner(fi)
	entry := fileEntry{
		exists: true,
		mode:   fi.Mode(),
		uid:    uid,
		gid:    gid,
	}
	if !needContent {
		return entry, false
	}
	// Opening a fifo or device node can block.
	if !fi.Mode().IsRegular() {
		entry.err = fmt.Errorf("%s is not a regular file", cleanPath)
		return entry, false
	}
	f, err := util.FSys.Open(resolved)
	if err != nil {
		entry.err = fmt.Errorf("opening %s: %w", cleanPath, err)
		return entry, false
	}
	data, readErr := io.ReadAll(f)
	closeErr := f.Close()
	if readErr != nil {
		entry.err = fmt.Errorf("reading %s: %w", cleanPath, readErr)
		return entry, false
	}
	if closeErr != nil {
		entry.err = fmt.Errorf("closing %s: %w", cleanPath, closeErr)
		return entry, false
	}
	entry.content = data
	return entry, false
}

func statOwner(fi os.FileInfo) (int, int) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return -1, -1
	}
	return int(st.Uid), int(st.Gid)
}

func hasPathPrefix(p, prefix string) bool {
	cleaned := filepath.Clean(p)
	return cleaned == prefix || strings.HasPrefix(cleaned, prefix+string(filepath.Separator))
}

func inspectImageLayers(img v1.Image, requests map[string]bool) (map[string]fileEntry, error) {
	layers, err := img.Layers()
	if err != nil {
		return nil, fmt.Errorf("reading image layers: %w", err)
	}

	results := make(map[string]fileEntry, len(requests))
	// pending maps the currently looked-up tar path to the original request paths waiting on it.
	pending := make(map[string][]string, len(requests))
	for cleanPath := range requests {
		tp := cleanTarPath(cleanPath)
		pending[tp] = append(pending[tp], cleanPath)
	}

	for hop := 0; len(pending) > 0; hop++ {
		if hop >= maxSymlinkHops {
			for _, keys := range pending {
				for _, key := range keys {
					results[key] = fileEntry{err: fmt.Errorf("too many levels of symbolic links resolving %s", key)}
				}
			}
			break
		}

		nextPending, err := scanLayersPass(layers, pending, requests, results)
		if err != nil {
			return nil, err
		}
		pending = nextPending
	}

	return results, nil
}

func scanLayersPass(layers []v1.Layer, pending map[string][]string, requests map[string]bool, results map[string]fileEntry) (map[string][]string, error) {
	nextPending := make(map[string][]string)
	whiteouts := make(map[string]struct{})
	opaqueDirs := make(map[string]struct{})
	shadowedPrefixes := make(map[string]struct{})
	implicitDirs := make(map[string]struct{})

	for i := len(layers) - 1; i >= 0 && len(pending) > 0; i-- {
		prefixes := collectPrefixes(pending)
		layerWhiteouts := make(map[string]struct{})
		layerOpaqueDirs := make(map[string]struct{})
		layerEntries := make(map[string]fileEntry)
		layerSymlinks := make(map[string]string)
		layerHardlinks := make(map[string]string)
		layerNonSymlinkPrefixes := make(map[string]struct{})

		err := readLayerTar(layers[i], func(hdr *tar.Header, tr *tar.Reader) error {
			name := cleanTarPath(hdr.Name)
			if isMaskedByUpperLayer(name, whiteouts, opaqueDirs) {
				return nil
			}
			base := path.Base(name)
			if base == ".wh..wh..opq" {
				layerOpaqueDirs[path.Dir(name)] = struct{}{}
				return nil
			}
			target, isWh := strings.CutPrefix(base, ".wh.")
			if isWh {
				layerWhiteouts[path.Join(path.Dir(name), target)] = struct{}{}
				return nil
			}

			keys, wanted := pending[name]
			if wanted {
				switch hdr.Typeflag {
				case tar.TypeSymlink:
					delete(layerEntries, name)
					delete(layerHardlinks, name)
					layerSymlinks[name] = hdr.Linkname
				case tar.TypeLink:
					delete(layerEntries, name)
					delete(layerSymlinks, name)
					layerHardlinks[name] = cleanTarPath(hdr.Linkname)
				default:
					delete(layerSymlinks, name)
					delete(layerHardlinks, name)
					entry, err := entryFromTarHeader(hdr, tr, requestsNeedContent(keys, requests))
					if err != nil {
						return err
					}
					layerEntries[name] = entry
				}
			}

			_, isPrefix := prefixes[name]
			if isPrefix {
				if hdr.Typeflag == tar.TypeSymlink {
					_, shadowed := shadowedPrefixes[name]
					if !shadowed {
						layerSymlinks[name] = hdr.Linkname
					}
				} else {
					delete(layerSymlinks, name)
					layerNonSymlinkPrefixes[name] = struct{}{}
				}
			}
			for cur := path.Dir(name); cur != "."; cur = path.Dir(cur) {
				_, wantedParent := pending[cur]
				if wantedParent {
					implicitDirs[cur] = struct{}{}
				}
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("reading layer %d: %w", i, err)
		}

		if len(layerHardlinks) > 0 {
			err = resolveLayerHardlinks(layers[i], layerHardlinks, pending, requests, layerEntries)
			if err != nil {
				return nil, fmt.Errorf("resolving hardlinks in layer %d: %w", i, err)
			}
		}

		for name, entry := range layerEntries {
			for _, key := range pending[name] {
				results[key] = entry
			}
			delete(pending, name)
		}

		for name, keys := range pending {
			target, ok := layerSymlinks[name]
			if ok {
				rewritten := resolveTarSymlink(name, target)
				nextPending[rewritten] = append(nextPending[rewritten], keys...)
				delete(pending, name)
				continue
			}
			rewritten, ok := rewriteAncestorSymlink(name, layerSymlinks)
			if ok {
				nextPending[rewritten] = append(nextPending[rewritten], keys...)
				delete(pending, name)
			}
		}

		maps.Copy(shadowedPrefixes, layerNonSymlinkPrefixes)
		maps.Copy(whiteouts, layerWhiteouts)
		maps.Copy(opaqueDirs, layerOpaqueDirs)

		for name, keys := range pending {
			if isMaskedByUpperLayer(name, whiteouts, opaqueDirs) {
				resolveUnmatched(name, keys, implicitDirs, requests, results)
				delete(pending, name)
			}
		}
	}

	for name, keys := range pending {
		resolveUnmatched(name, keys, implicitDirs, requests, results)
	}

	return nextPending, nil
}

func resolveUnmatched(name string, keys []string, implicitDirs map[string]struct{}, requests map[string]bool, results map[string]fileEntry) {
	_, implicit := implicitDirs[name]
	isDir := name == "." || implicit
	for _, key := range keys {
		if !isDir {
			results[key] = fileEntry{exists: false}
			continue
		}
		entry := fileEntry{exists: true, mode: os.ModeDir | 0o755}
		if requests[key] {
			entry.err = fmt.Errorf("%s is not a regular file", key)
		}
		results[key] = entry
	}
}

func resolveLayerHardlinks(layer v1.Layer, hardlinks map[string]string, pending map[string][]string, requests map[string]bool, entries map[string]fileEntry) error {
	targets := make(map[string][]string, len(hardlinks))
	for name, target := range hardlinks {
		targets[target] = append(targets[target], name)
	}
	return readLayerTar(layer, func(hdr *tar.Header, tr *tar.Reader) error {
		name := cleanTarPath(hdr.Name)
		linkNames, ok := targets[name]
		if !ok {
			return nil
		}
		needContent := false
		for _, ln := range linkNames {
			if requestsNeedContent(pending[ln], requests) {
				needContent = true
				break
			}
		}
		entry, err := entryFromTarHeader(hdr, tr, needContent)
		if err != nil {
			return err
		}
		for _, ln := range linkNames {
			entries[ln] = entry
		}
		return nil
	})
}

func readLayerTar(layer v1.Layer, fn func(*tar.Header, *tar.Reader) error) error {
	rc, err := layer.Uncompressed()
	if err != nil {
		return err
	}
	tr := tar.NewReader(rc)
	var readErr error
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			readErr = err
			break
		}
		err = fn(hdr, tr)
		if err != nil {
			readErr = err
			break
		}
	}
	closeErr := rc.Close()
	if readErr != nil {
		return readErr
	}
	return closeErr
}

func entryFromTarHeader(hdr *tar.Header, tr *tar.Reader, needContent bool) (fileEntry, error) {
	entry := fileEntry{
		exists: true,
		mode:   hdr.FileInfo().Mode(),
		uid:    hdr.Uid,
		gid:    hdr.Gid,
	}
	if !needContent {
		return entry, nil
	}
	if hdr.Typeflag != tar.TypeReg {
		entry.err = fmt.Errorf("%s is not a regular file", cleanTarPath(hdr.Name))
		return entry, nil
	}
	data, err := io.ReadAll(tr)
	if err != nil {
		return fileEntry{}, err
	}
	entry.content = data
	return entry, nil
}

func requestsNeedContent(keys []string, requests map[string]bool) bool {
	for _, key := range keys {
		if requests[key] {
			return true
		}
	}
	return false
}

func cleanTarPath(p string) string {
	trimmed := strings.TrimPrefix(path.Clean("/"+p), "/")
	if trimmed == "" {
		return "."
	}
	return trimmed
}

func resolveTarSymlink(entryPath, linkname string) string {
	if strings.HasPrefix(linkname, "/") {
		return cleanTarPath(linkname)
	}
	return cleanTarPath(path.Join(path.Dir(entryPath), linkname))
}

func collectPrefixes(pending map[string][]string) map[string]struct{} {
	prefixes := make(map[string]struct{})
	for name := range pending {
		for cur := path.Dir(name); cur != "."; cur = path.Dir(cur) {
			prefixes[cur] = struct{}{}
		}
	}
	return prefixes
}

func rewriteAncestorSymlink(name string, symlinks map[string]string) (string, bool) {
	if len(symlinks) == 0 {
		return "", false
	}
	// Walk deepest ancestor first so the nearest symlink wins.
	for cur := path.Dir(name); cur != "."; cur = path.Dir(cur) {
		target, ok := symlinks[cur]
		if !ok {
			continue
		}
		resolvedBase := resolveTarSymlink(cur, target)
		rest := strings.TrimPrefix(name, cur+"/")
		if resolvedBase == "." {
			return cleanTarPath(rest), true
		}
		return cleanTarPath(path.Join(resolvedBase, rest)), true
	}
	return "", false
}

func isMaskedByUpperLayer(name string, whiteouts, opaqueDirs map[string]struct{}) bool {
	if len(whiteouts) == 0 && len(opaqueDirs) == 0 {
		return false
	}
	_, ok := whiteouts[name]
	if ok {
		return true
	}
	if name == "." {
		return false
	}
	for cur := path.Dir(name); ; cur = path.Dir(cur) {
		_, opq := opaqueDirs[cur]
		_, wh := whiteouts[cur]
		if opq || wh {
			return true
		}
		if cur == "." {
			break
		}
	}
	return false
}
