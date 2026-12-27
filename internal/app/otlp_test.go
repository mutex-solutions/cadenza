package app

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	wire "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

func TestWireOmitsPrivateValuesEvenWhenSDKRecordedThem(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdk.NewTracerProvider(sdk.WithSpanProcessor(recorder))
	defer func() {
		if err := tp.Shutdown(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	m := &tracework.Monitor{Tracer: tp.Tracer("test")}
	const id = "0102030405060708090a0b0c0d0e0f10"
	ctx := m.Request(t.Context(), "00-"+id+"-1111111111111111-01")
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(attribute.String("title", "private-title"), attribute.String("file", "private-file.png"), attribute.String("account", "private-account"), attribute.String("artifact", "private-artifact"))
	span.AddEvent("private-text")
	span.SetStatus(codes.Error, "private-person@example.invalid from 192.0.2.1")
	tracework.SQL(ctx, "-- name: FindRow :one\nSELECT 'private-email'", time.Unix(1, 0))
	tracework.SQL(ctx, "SELECT 'private-token'", time.Unix(1, 0))
	tracework.Published(ctx, 1)
	tracework.Listen(ctx, "GET /things/{id}")
	if span.IsRecording() {
		t.Fatal("request still open during idle period")
	}
	_, end := tracework.Delivery(m.Background(t.Context()), "stream", 1)
	end()
	b := payload("server", recorder.Ended())
	var decoded wire.TracesData
	if err := proto.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	spans := decoded.ResourceSpans[0].ScopeSpans[0].Spans
	if len(spans) != 4 || spans[0].Name != "sql.FindRow" || spans[1].Name != "sql.SELECT" || spans[2].Name != "GET /things/{id}" || len(spans[3].Links) != 1 {
		t.Fatal("missing statement, route or link")
	}
	if !bytes.Equal(spans[0].ParentSpanId, spans[2].SpanId) || !bytes.Equal(spans[3].Links[0].SpanId, spans[2].SpanId) {
		t.Fatal("wrong parent or producer")
	}
	if bytes.Contains(b, []byte("private-")) || bytes.Contains(b, []byte("192.0.2.1")) {
		t.Fatal("SDK detail on the wire")
	}
}

func TestTraceSettingsFailClosed(t *testing.T) {
	for _, cfg := range []traceConfig{{endpoint: "http://private-token@server"}, {endpoint: "file:///private-token"}, {endpoint: "https://server", headers: "Authorization=private-token%0A"}} {
		if _, err := cfg.exporter(slog.Default()); err == nil || strings.Contains(err.Error(), "private-token") {
			t.Fatal("bad collector setting accepted or logged")
		}
	}
	for _, arg := range []string{"NaN", "-1", "2", "bad"} {
		if _, err := (traceConfig{sampler: "traceidratio", arg: arg}).sampling(slog.Default()); err == nil {
			t.Error("accepted", arg)
		}
	}
	for _, arg := range []string{"0", "1"} {
		sampler, err := (traceConfig{sampler: "parentbased_traceidratio", arg: arg}).sampling(slog.Default())
		if err != nil {
			t.Fatal(err)
		}
		tp := sdk.NewTracerProvider(sdk.WithSampler(sampler))
		m := &tracework.Monitor{Tracer: tp.Tracer("test")}
		for _, parent := range []string{"", "00-0102030405060708090a0b0c0d0e0f10-1111111111111111-00"} {
			ctx := m.Request(t.Context(), parent)
			if trace.SpanFromContext(ctx).IsRecording() != (arg == "1" && parent == "") {
				t.Error("sampler ignored ratio or parent")
			}
			tracework.Finish(ctx, "test")
		}
		if err := tp.Shutdown(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}
