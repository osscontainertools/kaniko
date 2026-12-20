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
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/sirupsen/logrus"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type fileProcessor struct {
	mu    sync.Mutex
	path  string
	spans []sdktrace.ReadOnlySpan
}

func (p *fileProcessor) OnStart(context.Context, sdktrace.ReadWriteSpan) {}

func (p *fileProcessor) OnEnd(s sdktrace.ReadOnlySpan) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.spans = append(p.spans, s)
}

func (p *fileProcessor) ForceFlush(context.Context) error { return nil }

func (p *fileProcessor) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	err := writeTrace(ctx, p.path, p.spans)
	if err != nil {
		logrus.Warnf("tracing: writing trace to %s: %v", p.path, err)
	}
	return err
}

func writeTrace(ctx context.Context, path string, spans []sdktrace.ReadOnlySpan) error {
	data, err := encodeOTLPJSON(ctx, spans)
	if err != nil {
		return err
	}
	err = os.MkdirAll(filepath.Dir(path), 0o755)
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// the OTLP/JSON encoder, which hex-encodes trace and span IDs, is internal to
// otlptracehttp, so the request it would send is captured instead.
func encodeOTLPJSON(ctx context.Context, spans []sdktrace.ReadOnlySpan) ([]byte, error) {
	var payload []byte
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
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
		otlptracehttp.WithMaxRequestSize(0),
		otlptracehttp.WithHTTPClient(&http.Client{Transport: transport}),
	)
	if err != nil {
		return nil, err
	}
	err = errors.Join(exp.ExportSpans(ctx, spans), exp.Shutdown(ctx))
	if err != nil {
		return nil, err
	}
	return payload, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
