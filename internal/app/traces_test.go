package app

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	wire "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

type captureOTLP struct {
	bytes.Buffer
	bad bool
}

func (c *captureOTLP) RoundTrip(r *http.Request) (*http.Response, error) {
	c.bad = c.bad || r.Method != "POST" || r.URL.String() != "https://collector.invalid/base/v1/traces" || r.Header.Get("Content-Type") != "application/x-protobuf" || r.Header.Get("Authorization") != "Bearer private-secret"
	body, _ := io.ReadAll(r.Body)
	r.Body.Close()
	var traces wire.TracesData
	if proto.Unmarshal(body, &traces) != nil || len(traces.ResourceSpans) != 1 {
		c.bad = true
	}
	c.checkSpans(&traces)
	c.Write(body)
	return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
}

func TestPrivateRequestTraces(t *testing.T) {
	const id = "0102030405060708090a0b0c0d0e0f10"
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	for _, mode := range []string{"disabled", "always_off", "always_on"} {
		t.Run(mode, func(t *testing.T) {
			capture := new(captureOTLP)
			http.DefaultTransport = capture
			settings := map[string]string{"CADENZA_DATA_DIR": t.TempDir(), "CADENZA_METRICS_TOKEN": metricsToken, "OTEL_SERVICE_NAME": "test-server", "OTEL_EXPORTER_OTLP_HEADERS": "Authorization=Bearer%20private-secret"}
			if mode != "disabled" {
				settings["OTEL_EXPORTER_OTLP_ENDPOINT"] = "https://collector.invalid/base"
				settings["OTEL_TRACES_SAMPLER"] = mode
			}
			cfg, err := LoadConfig(env(settings))
			if err != nil {
				t.Fatal(err)
			}
			var logs bytes.Buffer
			s, err := New(t.Context(), cfg, "test", slog.New(slog.NewTextHandler(&logs, nil)))
			if err != nil {
				t.Fatal(err)
			}
			requestTraceSamples(t, s, id)
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if mode != "disabled" && !strings.Contains(logs.String(), "trace_id="+id) {
				t.Error("missing trace id in log")
			}
			if mode != "always_on" {
				if capture.Len() != 0 {
					t.Error("unexpected export")
				}
				return
			}
			if capture.bad || strings.Contains(capture.String(), "private-") {
				t.Error("unsafe trace or headers")
			}
			for _, want := range []string{"test-server", "GET /api/v1/threads/{id}", "usecase.version", "permission.authenticate", "sql."} {
				if !strings.Contains(capture.String(), want) {
					t.Errorf("missing span data: %s", want)
				}
			}
		})
	}
}

func (c *captureOTLP) checkSpans(traces *wire.TracesData) {
	for _, rs := range traces.ResourceSpans {
		for _, g := range rs.ScopeSpans {
			for _, s := range g.Spans {
				if len(s.TraceId) != 16 || len(s.SpanId) != 8 || s.StartTimeUnixNano == 0 || s.EndTimeUnixNano < s.StartTimeUnixNano || len(s.Attributes)+len(s.Events) != 0 || s.TraceState != "" {
					c.bad = true
				}
			}
		}
	}
}

func requestTraceSamples(t *testing.T, s *Server, id string) {
	t.Helper()
	for _, path := range []string{"/api/v1/version", "/api/v1/threads/private-title?email=private-email", "/metrics"} {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = "localhost"
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("traceparent", "00-"+id+"-1111111111111111-01")
		r.Header.Set("Baggage", "name=private-person")
		r.Header.Set("Authorization", "Bearer cz_sk_private-token")
		if path == "/metrics" {
			r.Header.Set("Authorization", "Bearer "+metricsToken)
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if path == "/metrics" {
			const prefix = `cadenza_sql_statements_total{route="GET /api/v1/threads/{id}"} `
			_, sample, found := strings.Cut(w.Body.String(), prefix)
			value, _, _ := strings.Cut(sample, "\n")
			if n, err := strconv.ParseUint(value, 10, 64); !found || err != nil || n == 0 {
				t.Errorf("session lookup did not count SQL on the threads route: %q", value)
			}
			for _, metric := range []string{"cadenza_write_queue_seconds_total", "cadenza_waits_active", "cadenza_stream_deliveries_total"} {
				if !strings.Contains(w.Body.String(), metric) {
					t.Errorf("missing %s (status %d)", metric, w.Code)
				}
			}
		}
	}
}
