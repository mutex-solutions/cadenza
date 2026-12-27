package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	sdk "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/protobuf/encoding/protowire"
)

// otlp is an HTTP-only SDK exporter. TracesData and ExportTraceServiceRequest
// share field 1, repeated ResourceSpans. This avoids linking a gRPC server.
type otlp struct {
	service, url string
	headers      http.Header
	log          *slog.Logger

	// The SDK calls ExportSpans synchronously, one batch at a time.
	nextWarning time.Time
	lost        int
	lastError   error
}

func (e *otlp) Shutdown(context.Context) error { return nil }

func (e *otlp) ExportSpans(ctx context.Context, batch []sdk.ReadOnlySpan) error {
	if err := e.send(ctx, batch); err != nil {
		e.lost += len(batch)
		e.lastError = err
	}
	// Report suppressed losses even if the collector has recovered.
	if now := time.Now(); e.lost > 0 && !now.Before(e.nextWarning) {
		e.log.Warn("trace export lost spans", "lost_spans", e.lost, "error", e.lastError)
		e.nextWarning = now.Add(time.Minute)
		e.lost = 0
		e.lastError = nil
	}
	// Returning the error would also log every failure via the global SDK handler.
	return nil
}

func (e *otlp) send(ctx context.Context, batch []sdk.ReadOnlySpan) error {
	body := payload(e.service, batch)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.url, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid OTLP request")
	}
	req.Header = e.headers.Clone()
	// A redirect could forward collector credentials and spans to another site.
	client := http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("sending OTLP spans failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("collector refused OTLP spans")
	}
	return nil
}

// field appends one length-delimited field (a string, bytes or nested message).
func field(b []byte, n protowire.Number, data []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(b, n, protowire.BytesType), data)
}

func payload(service string, batch []sdk.ReadOnlySpan) []byte {
	attr := field(nil, 1, []byte("service.name"))
	attr = field(attr, 2, field(nil, 1, []byte(service)))
	resourceSpans := field(nil, 1, field(nil, 1, attr))
	scope := field(nil, 1, field(nil, 1, []byte("cadenza")))
	for _, s := range batch {
		scope = field(scope, 2, exportSpan(s))
	}
	return field(nil, 1, field(resourceSpans, 2, scope))
}

// Only these fields of opentelemetry.proto.trace.v1.Span cross the wire.
// Never forward events (including panics), status text, attributes or tracestate.
func exportSpan(s sdk.ReadOnlySpan) []byte {
	t, id := s.SpanContext().TraceID(), s.SpanContext().SpanID()
	b := field(nil, 1, t[:])
	b = field(b, 2, id[:])
	if p := s.Parent().SpanID(); p.IsValid() {
		b = field(b, 4, p[:])
	}
	b = field(b, 5, []byte(s.Name()))
	b = protowire.AppendVarint(protowire.AppendTag(b, 6, protowire.VarintType), uint64(max(0, s.SpanKind())))
	b = protowire.AppendFixed64(protowire.AppendTag(b, 7, protowire.Fixed64Type), uint64(s.StartTime().UnixNano()))
	b = protowire.AppendFixed64(protowire.AppendTag(b, 8, protowire.Fixed64Type), uint64(s.EndTime().UnixNano()))
	for _, l := range s.Links() {
		t, id := l.SpanContext.TraceID(), l.SpanContext.SpanID()
		b = field(b, 13, field(field(nil, 1, t[:]), 2, id[:]))
	}
	return protowire.AppendFixed32(protowire.AppendTag(b, 16, protowire.Fixed32Type), 1)
}
