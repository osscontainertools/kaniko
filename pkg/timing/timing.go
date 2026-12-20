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

package timing

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/osscontainertools/kaniko/pkg/assert"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

var (
	tracerMu  sync.Mutex
	tracer    trace.Tracer
	parentCtx = context.Background()
)

// Scope begins a span for category and makes it the parent of spans started until
// the returned function runs, which also ends the span. Only the sequential build
// path may use it, work handed to a goroutine has to name its parent with
// StartChild instead.
func Scope(category string) (trace.Span, func()) {
	assert.Assert("timing.scope.container", containerCategories[category], "timing.Scope: %v is not a container category", category)
	span := start(nil, category)
	id := span.SpanContext().SpanID()
	tracerMu.Lock()
	prev := parentCtx
	parentCtx = trace.ContextWithSpan(parentCtx, span)
	tracerMu.Unlock()
	closed := false
	return span, func() {
		tracerMu.Lock()
		innermost, first := trace.SpanFromContext(parentCtx).SpanContext().SpanID(), !closed
		if first {
			parentCtx = prev
			closed = true
		}
		tracerMu.Unlock()
		assert.Assert("timing.scope.nesting", !first || innermost == id, "timing.Scope: innermost scope is not the span being closed")
		span.End()
	}
}

func SetTracer(ctx context.Context, t trace.Tracer) {
	tracerMu.Lock()
	defer tracerMu.Unlock()
	parentCtx = ctx
	tracer = t
}

// AddEvent records an event on the innermost Scope span.
func AddEvent(name string, attrs ...attribute.KeyValue) {
	tracerMu.Lock()
	ctx := parentCtx
	tracerMu.Unlock()
	trace.SpanFromContext(ctx).AddEvent(name, trace.WithAttributes(attrs...))
}

func TracingEnabled() bool {
	tracerMu.Lock()
	defer tracerMu.Unlock()
	return tracer != nil
}

var noSpanCategories = map[string]bool{
	"Hashing files": true,
}

var (
	PathsWalked      atomic.Int64
	FilesHashed      atomic.Int64
	BytesHashed      atomic.Int64
	ExtractedEntries atomic.Int64
	ExtractedBytes   atomic.Int64
	KeyFilesHashed   atomic.Int64
	KeyBytesHashed   atomic.Int64
)

var counters = [...]struct {
	key   string
	value *atomic.Int64
}{
	{"kaniko.walk.paths", &PathsWalked},
	{"kaniko.hash.files", &FilesHashed},
	{"kaniko.hash.bytes", &BytesHashed},
	{"kaniko.extract.entries", &ExtractedEntries},
	{"kaniko.extract.bytes", &ExtractedBytes},
	{"kaniko.cache_key.hash.files", &KeyFilesHashed},
	{"kaniko.cache_key.hash.bytes", &KeyBytesHashed},
}

func counterAttributes(base [len(counters)]int64) []attribute.KeyValue {
	var attrs []attribute.KeyValue
	for i, counter := range counters {
		d := counter.value.Load() - base[i]
		if d != 0 {
			attrs = append(attrs, attribute.Int64(counter.key, d))
		}
	}
	return attrs
}

func CounterTotals() []attribute.KeyValue {
	return counterAttributes([len(counters)]int64{})
}

// Only on the sequential build path, a goroutine running beside the span would be counted in.
func StartCounted(category string) trace.Span {
	span := Start(category)
	if !span.IsRecording() {
		return span
	}
	c := countedSpan{Span: span}
	for i, counter := range counters {
		c.base[i] = counter.value.Load()
	}
	return c
}

type countedSpan struct {
	trace.Span
	base [len(counters)]int64
}

func (s countedSpan) End(options ...trace.SpanEndOption) {
	s.SetAttributes(counterAttributes(s.base)...)
	s.Span.End(options...)
}

// SetAttributes sets attributes on the innermost Scope span.
func SetAttributes(attrs ...attribute.KeyValue) {
	tracerMu.Lock()
	ctx := parentCtx
	tracerMu.Unlock()
	trace.SpanFromContext(ctx).SetAttributes(attrs...)
}

var networkCategories = map[string]bool{
	"Retrieving Source Image":    true,
	"Downloading base image":     true,
	"Pushing cached layer":       true,
	"Pushing cache pointer":      true,
	"Looking up cached layer":    true,
	"Pushing image":              true,
	"Awaiting cache uploads":     true,
	"Total Push Time":            true,
	"Checking push permissions":  true,
	"Exchanging telemetry token": true,
	"Fetching build context":     true,
}

var containerCategories = map[string]bool{
	"Stage":                         true,
	"Command":                       true,
	"Total Build Time":              true,
	"Planning":                      true,
	"Resolving Extra Stage Digests": true,
	"Fetching Extra Stages":         true,
	"Setting up build":              true,
}

func phaseFor(category string) string {
	if containerCategories[category] {
		return ""
	}
	if networkCategories[category] {
		return "network"
	}
	return "kaniko"
}

// Start begins a span for category, or a noop span when the category is not traced.
func Start(category string) trace.Span {
	return start(nil, category)
}

// StartChild begins a span for category nested under parent.
func StartChild(parent trace.Span, category string) trace.Span {
	return start(parent, category)
}

func Record(category string, begin, end time.Time) {
	span := start(nil, category, trace.WithTimestamp(begin))
	span.End(trace.WithTimestamp(end))
}

func RecordChild(parent trace.Span, category string, begin, end time.Time) {
	span := start(parent, category, trace.WithTimestamp(begin))
	span.End(trace.WithTimestamp(end))
}

func start(parent trace.Span, category string, opts ...trace.SpanStartOption) trace.Span {
	tracerMu.Lock()
	tr, ctx := tracer, parentCtx
	tracerMu.Unlock()
	if tr == nil || noSpanCategories[category] {
		return noop.Span{}
	}
	if parent != nil && parent.SpanContext().IsValid() {
		ctx = trace.ContextWithSpan(ctx, parent)
	}
	_, span := tr.Start(ctx, category, opts...)
	phase := phaseFor(category)
	if phase != "" {
		span.SetAttributes(attribute.String("kaniko.phase", phase))
	}
	return span
}
