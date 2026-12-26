// Package tracework records named work, never arguments or results. Each
// server owns its provider; a process may run several independent servers.
package tracework

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// Monitor is installed only for metrics or tracing.
type Monitor struct {
	Tracer         trace.Tracer
	Waits          atomic.Int64
	Streams, Wakes atomic.Uint64
	events         [4096]atomic.Pointer[cause]
}
type key struct{}
type work struct {
	m                  *Monitor
	root               trace.Span
	statements, queued atomic.Uint64
}

func current(ctx context.Context) *work { w, _ := ctx.Value(key{}).(*work); return w }

// Background gives jobs access to the same links, without a long-lived span.
func (m *Monitor) Background(ctx context.Context) context.Context {
	if m == nil || m.Tracer == nil {
		return ctx
	}
	return context.WithValue(ctx, key{}, &work{m: m})
}

// Request reads only traceparent, never tracestate, baggage or other headers.
func (m *Monitor) Request(ctx context.Context, parent string) context.Context {
	w := &work{m: m}
	if m.Tracer != nil {
		if parent != "" {
			ctx = propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": parent})
		}
		ctx, w.root = m.Tracer.Start(ctx, "request", trace.WithSpanKind(trace.SpanKindServer))
	}
	return context.WithValue(ctx, key{}, w)
}

// Finish ends the request when the mux knows its pattern. End is idempotent:
// a stream ends its opening span before it starts listening.
func Finish(ctx context.Context, pattern string) (statements, queued uint64) {
	w := current(ctx)
	if w == nil {
		return 0, 0
	}
	if w.root != nil && w.root.IsRecording() {
		w.root.SetName(pattern)
		w.root.End()
	}
	return w.statements.Load(), w.queued.Load()
}

// Log correlates request messages even when sampling drops their spans.
func Log(ctx context.Context, l *slog.Logger) *slog.Logger {
	if id := trace.SpanContextFromContext(ctx).TraceID(); id.IsValid() {
		return l.With("trace_id", id.String())
	}
	return l
}

// Listen ends the request and its current operation before an idle period.
func Listen(ctx context.Context, pattern string) {
	if w := current(ctx); w != nil && w.root != nil {
		s := trace.SpanFromContext(ctx)
		if s.SpanContext().SpanID() != w.root.SpanContext().SpanID() {
			s.End()
		}
		Finish(ctx, pattern)
	}
}

// Enabled reports whether a server installed tracing on this request.
func Enabled(ctx context.Context) bool { w := current(ctx); return w != nil && w.m.Tracer != nil }

func noop() {}

// Start takes a code constant or a registered operation, not input from a caller.
func Start(ctx context.Context, name string) (context.Context, func()) {
	w := current(ctx)
	if w == nil || w.m.Tracer == nil {
		return ctx, noop
	}
	ctx, s := w.m.Tracer.Start(ctx, name)
	return ctx, func() { s.End() }
}

// Queued measures SQLite's writer gate, separate from database/sql pool waits.
func Queued(ctx context.Context, start time.Time) {
	if w := current(ctx); w != nil {
		w.queued.Add(uint64(max(time.Since(start), 0)))
		w.timed(ctx, "write.queue", start)
	}
}
func (w *work) timed(ctx context.Context, name string, start time.Time) {
	if w.m.Tracer != nil {
		end := time.Now()
		_, s := w.m.Tracer.Start(ctx, name, trace.WithTimestamp(start))
		s.End(trace.WithTimestamp(end))
	}
}
