//go:build otel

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

package tracing

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func parseFileEndpoint(raw string) (path string, isFile bool, err error) {
	u, err := url.Parse(raw)
	if err != nil {
		if strings.HasPrefix(strings.ToLower(raw), "file:") {
			return "", true, fmt.Errorf("invalid %s=%q: %w", EndpointEnv, raw, err)
		}
		return "", false, nil
	}
	if u.Scheme != "file" {
		return "", false, nil
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", true, fmt.Errorf("%s=%q has host %q; local file endpoints must omit the host (e.g. file:///path/to/trace.json)", EndpointEnv, raw, u.Host)
	}
	p := u.Path
	if p == "" {
		p = u.Opaque
	}
	cleaned := filepath.Clean(p)
	if p == "" || strings.HasSuffix(p, "/") || cleaned == "/" || cleaned == "." {
		return "", true, fmt.Errorf("%s=%q must point to a file path, not a directory", EndpointEnv, raw)
	}
	// Resolve relative paths now, before runBuildTargets chdirs to "/".
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return "", true, fmt.Errorf("resolving %s: %w", cleaned, err)
	}
	return abs, true, nil
}

func writeFileTrace(ctx context.Context, path string, spans []sdktrace.ReadOnlySpan) error {
	if len(spans) == 0 {
		return nil
	}
	data, err := encodeOTLPJSON(ctx, spans)
	if err != nil {
		return fmt.Errorf("encoding trace for %s: %w", path, err)
	}
	return writeTraceFile(ctx, path, append(data, '\n'))
}

// Reuses otlptracehttp's OTLP/JSON encoder with an in-memory RoundTripper so
// trace/span IDs are hex-encoded per the OTLP/JSON spec without network I/O.
func encodeOTLPJSON(ctx context.Context, spans []sdktrace.ReadOnlySpan) ([]byte, error) {
	var payload []byte
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Body != nil {
			defer req.Body.Close()
		}
		var err error
		payload, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: req}, nil
	})
	exp, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL("https://localhost/v1/traces"),
		otlptracehttp.WithEncoding(otlptracehttp.EncodingJSON),
		otlptracehttp.WithCompression(otlptracehttp.NoCompression),
		otlptracehttp.WithHeaders(nil),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
		otlptracehttp.WithMaxRequestSize(0),
		otlptracehttp.WithHTTPClient(&http.Client{Transport: transport}),
	)
	if err != nil {
		return nil, err
	}
	exportErr := exp.ExportSpans(ctx, spans)
	shutdownErr := exp.Shutdown(ctx)
	err = errors.Join(exportErr, shutdownErr)
	if err != nil {
		return nil, err
	}
	return payload, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// Runs in a goroutine so Shutdown's deadline bounds stalled network
// filesystems; writes to a temp file in the target directory and renames it
// into place so a stalled or interrupted write never leaves partial JSON.
func writeTraceFile(ctx context.Context, path string, data []byte) error {
	done := make(chan error, 1)
	go func() {
		done <- writeRegularTraceFile(ctx, path, data)
	}()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		err = ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("writing trace to %s: %w", path, err)
	}
	return nil
}

func writeRegularTraceFile(ctx context.Context, path string, data []byte) error {
	target := path
	info, err := os.Stat(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else {
		if !info.Mode().IsRegular() {
			return errors.New("target is not a regular file")
		}
		// Resolve existing symlinks so rename updates the symlink target instead of replacing the link.
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		target = resolved
	}

	dir := filepath.Dir(target)
	err = os.MkdirAll(dir, 0o755)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".kaniko-trace-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	renamed := false
	defer func() {
		if renamed {
			return
		}
		rmErr := os.Remove(tmpPath)
		if rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			logrus.Debugf("tracing: removing temp trace file %s: %v", tmpPath, rmErr)
		}
	}()

	_, err = tmp.Write(data)
	if err != nil {
		return errors.Join(err, tmp.Close())
	}
	err = tmp.Chmod(0o644)
	if err != nil {
		return errors.Join(err, tmp.Close())
	}
	err = tmp.Close()
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	err = os.Rename(tmpPath, target)
	if err != nil {
		return err
	}
	renamed = true
	return nil
}
