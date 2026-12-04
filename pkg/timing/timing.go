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
	"time"

	"github.com/osscontainertools/kaniko/pkg/assert"
	"github.com/osscontainertools/kaniko/pkg/metrics"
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
	var base metrics.Totals
	if span.IsRecording() && metrics.Enabled() {
		base = metrics.Load()
	}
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
		if first && base != nil {
			span.SetAttributes(Int64Attributes(base.Attributes())...)
		}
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

// SetAttributes sets attributes on the innermost Scope span.
func SetAttributes(attrs ...attribute.KeyValue) {
	tracerMu.Lock()
	ctx := parentCtx
	tracerMu.Unlock()
	trace.SpanFromContext(ctx).SetAttributes(attrs...)
}

// Int64Attributes turns counters into attributes under the kaniko. namespace.
func Int64Attributes(values map[string]int64) []attribute.KeyValue {
	attrs := make([]attribute.KeyValue, 0, len(values))
	for k, v := range values {
		attrs = append(attrs, attribute.Int64("kaniko."+k, v))
	}
	return attrs
}

func TracingEnabled() bool {
	tracerMu.Lock()
	defer tracerMu.Unlock()
	return tracer != nil
}

var noSpanCategories = map[string]bool{
	"Hashing files":                   true,
	"Walking filesystem with timeout": true,
	"Walking filesystem with Stat":    true,
	"Resolving Paths":                 true,
	"Writing tar file":                true,
}

var networkCategories = map[string]bool{
	"Retrieving Source Image":    true,
	"Downloading base image":     true,
	"Pushing cached layer":       true,
	"Pushing cache pointer":      true,
	"Resolving cache pointer":    true,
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
