package tracework

import (
	"context"

	"go.opentelemetry.io/otel/trace"
)

// A bounded history allows several listeners to link to the same commit.
// Check the full sequence on lookup: a slow listener never links to a newer event.
type cause struct {
	seq  int64
	span trace.SpanContext
}

// Published records the cause before the bus can release seq.
func Published(ctx context.Context, seq int64) {
	w := current(ctx)
	if w == nil || w.m.Tracer == nil || seq <= 0 {
		return
	}
	events := &w.m.events
	events[seq%int64(len(events))].Store(&cause{seq, trace.SpanContextFromContext(ctx)})
}

// Delivery starts independent work linked to the writer, not a child of an idle stream.
func Delivery(ctx context.Context, kind string, seq int64) (context.Context, func()) {
	w := current(ctx)
	if w == nil {
		return ctx, noop
	}
	switch kind {
	case "stream":
		w.m.Streams.Add(1)
	case "wait":
		if seq > 0 {
			w.m.Wakes.Add(1)
		}
	}
	if w.m.Tracer == nil {
		return ctx, noop
	}
	var parent trace.SpanContext
	events := &w.m.events
	if seq > 0 {
		if e := events[seq%int64(len(events))].Load(); e != nil && e.seq == seq {
			parent = e.span
		}
	}
	return Linked(ctx, "delivery."+kind, parent)
}

// Cause keeps just the producer's span identity on a queued job.
type Cause = trace.SpanContext

// Capture takes a link without keeping the request alive.
func Capture(ctx context.Context) Cause { return trace.SpanContextFromContext(ctx) }

// Linked starts a new trace with links to the writer and listener.
func Linked(ctx context.Context, name string, parent Cause) (context.Context, func()) {
	w := current(ctx)
	if w == nil || w.m.Tracer == nil {
		return ctx, noop
	}
	var links []trace.Link
	if parent.IsValid() {
		links = append(links, trace.Link{SpanContext: parent})
	}
	if request := Capture(ctx); request.IsValid() {
		links = append(links, trace.Link{SpanContext: request})
	}
	ctx, s := w.m.Tracer.Start(ctx, name, trace.WithNewRoot(), trace.WithLinks(links...))
	return ctx, func() { s.End() }
}

// Waiting counts calls currently suspended for an event.
func Waiting(ctx context.Context) func() {
	w := current(ctx)
	if w == nil {
		return noop
	}
	w.m.Waits.Add(1)
	return func() { w.m.Waits.Add(-1) }
}

// Wait owns only the spans after a nap. An immediate reply stays in the
// opening operation, and each new check links back to that same operation.
type Wait struct{ end func() }

// Pause ends the current check before listening for events.
func (w *Wait) Pause(opening context.Context, pattern string) {
	if w.end == nil {
		Listen(opening, pattern)
		return
	}
	w.End()
}

// Resume starts a check. A timer or a missed event has no producer (seq zero).
func (w *Wait) Resume(opening context.Context, seq int64) context.Context {
	ctx, end := Delivery(opening, "wait", seq)
	w.end = end
	return ctx
}

// End finishes the last delivery, if any.
func (w *Wait) End() {
	if w.end != nil {
		w.end()
		w.end = nil
	}
}

// WithSpan keeps the client's cancellation while tracing the current check.
func WithSpan(client, check context.Context) context.Context {
	if !Enabled(check) {
		return client
	}
	return trace.ContextWithSpan(client, trace.SpanFromContext(check))
}
