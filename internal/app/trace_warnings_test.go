package app

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

func TestUnknownTraceSamplerUsesDefault(t *testing.T) {
	cfg, err := LoadConfig(env(map[string]string{
		"CADENZA_DATA_DIR": t.TempDir(), "OTEL_EXPORTER_OTLP_ENDPOINT": "https://collector.invalid",
		"OTEL_TRACES_SAMPLER": "jaeger_remote",
	}))
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	s, err := New(t.Context(), cfg, "test", slog.New(slog.NewTextHandler(&logs, nil)), WithSpanExporter(tracetest.NewInMemoryExporter()))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "OTEL_TRACES_SAMPLER") {
		t.Error("missing sampler warning")
	}
	for _, parent := range []string{"", "00-0102030405060708090a0b0c0d0e0f10-1111111111111111-00"} {
		ctx := s.requests.Work.Request(t.Context(), parent)
		if trace.SpanFromContext(ctx).IsRecording() != (parent == "") {
			t.Error("expected parentbased_always_on")
		}
		tracework.Finish(ctx, "test")
	}
}

type failingCollector struct{ calls int }

func (c *failingCollector) RoundTrip(r *http.Request) (*http.Response, error) {
	r.Body.Close()
	c.calls++
	switch c.calls {
	case 1:
		return nil, errors.New("private-network-detail")
	case 2, 3:
		return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
	default:
		return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
	}
}

func TestTraceSendWarningsCountLostSpansOncePerMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		collector := new(failingCollector)
		old := http.DefaultTransport
		http.DefaultTransport = collector
		defer func() { http.DefaultTransport = old }()
		cfg, err := LoadConfig(env(map[string]string{
			"CADENZA_DATA_DIR": t.TempDir(), "OTEL_EXPORTER_OTLP_ENDPOINT": "https://collector.invalid/private-path",
		}))
		if err != nil {
			t.Fatal(err)
		}
		var logs bytes.Buffer
		s, err := New(t.Context(), cfg, "test", slog.New(slog.NewJSONHandler(&logs, nil)))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		send := func(n int) {
			for range n {
				_, span := s.requests.Work.Tracer.Start(t.Context(), "test")
				span.End()
			}
			<-time.After(time.Second)
			synctest.Wait()
		}
		send(2)
		send(3)
		<-time.After(57 * time.Second)
		send(4)
		if collector.calls != 3 || strings.Count(logs.String(), `"lost_spans":`) != 1 || !strings.Contains(logs.String(), `"lost_spans":2`) || !strings.Contains(logs.String(), `"level":"WARN"`) {
			t.Errorf("want one JSON warning for 2 lost spans after 3 sends; got %d sends and %d warnings", collector.calls, strings.Count(logs.String(), `"lost_spans":`))
		}
		send(1)
		if strings.Count(logs.String(), `"lost_spans":`) != 2 || !strings.Contains(logs.String(), `"lost_spans":7`) || strings.Contains(logs.String(), "private-") {
			t.Error("expected a safe summary of 7 lost spans on recovery")
		}
	})
}
