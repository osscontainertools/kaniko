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
	"sync"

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
	if p == "" && u.Opaque != "" {
		p = u.Opaque
	}
	if p == "" || strings.HasSuffix(p, "/") {
		return "", true, fmt.Errorf("%s=%q must point to a file path, not a directory", EndpointEnv, raw)
	}
	cleaned := filepath.Clean(p)
	if cleaned == "/" || cleaned == "." {
		return "", true, fmt.Errorf("%s=%q must point to a file path, not a directory", EndpointEnv, raw)
	}
	return cleaned, true, nil
}

// Reuses otlptracehttp's OTLP/JSON encoder with a local RoundTripper so
// trace/span IDs are hex-encoded per the OTLP/JSON spec without network I/O.
func newFileExporter(ctx context.Context, path string) (sdktrace.SpanExporter, error) {
	return otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL("https://localhost/v1/traces"),
		otlptracehttp.WithEncoding(otlptracehttp.EncodingJSON),
		otlptracehttp.WithCompression(otlptracehttp.NoCompression),
		otlptracehttp.WithHeaders(nil),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
		otlptracehttp.WithMaxRequestSize(0),
		otlptracehttp.WithHTTPClient(&http.Client{Transport: fileTransport{path: path}}),
	)
}

// Buffers ended spans in memory and writes once at Shutdown so the trace file
// stays out of image snapshots and survives DeleteFilesystem between stages.
type fileSpanProcessor struct {
	mu       sync.Mutex
	exporter sdktrace.SpanExporter
	spans    []sdktrace.ReadOnlySpan
	stopped  bool
}

func (p *fileSpanProcessor) OnStart(context.Context, sdktrace.ReadWriteSpan) {}

func (p *fileSpanProcessor) OnEnd(s sdktrace.ReadOnlySpan) {
	if !s.SpanContext().IsSampled() {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.stopped {
		p.spans = append(p.spans, s)
	}
}

func (p *fileSpanProcessor) ForceFlush(ctx context.Context) error {
	p.mu.Lock()
	spans := p.spans
	p.spans = nil
	p.mu.Unlock()
	if len(spans) == 0 {
		return nil
	}
	return unwrapTransportError(p.exporter.ExportSpans(ctx, spans))
}

func (p *fileSpanProcessor) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return nil
	}
	p.stopped = true
	spans := p.spans
	p.spans = nil
	p.mu.Unlock()

	var exportErr error
	if len(spans) > 0 {
		exportErr = unwrapTransportError(p.exporter.ExportSpans(ctx, spans))
	}
	return errors.Join(exportErr, p.exporter.Shutdown(ctx))
}

func unwrapTransportError(err error) error {
	uerr, ok := errors.AsType[*url.Error](err)
	if ok {
		return uerr.Err
	}
	return err
}

type fileTransport struct {
	path string
}

func (t fileTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	data, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	err = writeTraceFile(req.Context(), t.path, data)
	if err != nil {
		return nil, err
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       http.NoBody,
		Request:    req,
	}, nil
}

// Runs in a goroutine so Shutdown's deadline bounds stalled network
// filesystems; writes to a temp file in the target directory and renames it
// into place so a stalled or interrupted write never leaves partial JSON.
func writeTraceFile(ctx context.Context, path string, data []byte) error {
	done := make(chan error, 1)
	go func() {
		done <- writeRegularTraceFile(ctx, path, data)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("writing trace to %s: %w", path, ctx.Err())
	}
}

func writeRegularTraceFile(ctx context.Context, path string, data []byte) error {
	target := path
	info, err := os.Stat(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("writing trace to %s: %w", path, err)
		}
	} else {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("writing trace to %s: target is not a regular file", path)
		}
		// Resolve existing symlinks so rename updates the symlink target instead of replacing the link.
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return fmt.Errorf("writing trace to %s: %w", path, err)
		}
		target = resolved
	}

	dir := filepath.Dir(target)
	err = os.MkdirAll(dir, 0o755)
	if err != nil {
		return fmt.Errorf("writing trace to %s: %w", path, err)
	}

	tmp, err := os.CreateTemp(dir, ".kaniko-trace-*.tmp")
	if err != nil {
		return fmt.Errorf("writing trace to %s: %w", path, err)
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
		return fmt.Errorf("writing trace to %s: %w", path, errors.Join(err, tmp.Close()))
	}
	err = tmp.Chmod(0o644)
	if err != nil {
		return fmt.Errorf("writing trace to %s: %w", path, errors.Join(err, tmp.Close()))
	}
	err = tmp.Close()
	if err != nil {
		return fmt.Errorf("writing trace to %s: %w", path, err)
	}
	if ctx.Err() != nil {
		return fmt.Errorf("writing trace to %s: %w", path, ctx.Err())
	}
	err = os.Rename(tmpPath, target)
	if err != nil {
		return fmt.Errorf("writing trace to %s: %w", path, err)
	}
	renamed = true
	return nil
}
