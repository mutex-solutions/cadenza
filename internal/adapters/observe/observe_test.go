package observe

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestAcceptableID(t *testing.T) {
	for id, want := range map[string]bool{"abc-123_x.y:z": true, "": false, strings.Repeat("a", 65): false,
		"has space": false, "new\nline": false, `quote"`: false} {
		if got := acceptableID(id); got != want {
			t.Errorf("acceptableID(%q) = %v", id, got)
		}
	}
	if a, b := newID(), newID(); a == b || len(a) != 16 || !acceptableID(a) {
		t.Fatalf("ids %q %q", a, b)
	}
}

// served runs one request through Handler around a mux, returning the
// response and the log.
func served(t *testing.T, m *Requests, req *http.Request) (*httptest.ResponseRecorder, string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/threads/{id}", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("hello")) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	rec := httptest.NewRecorder()
	Handler(mux, log, m, "GET /healthz").ServeHTTP(rec, req)
	return rec, logs.String()
}

func TestHandlerLogsTheRouteNotTheRequest(t *testing.T) {
	m := NewRequests()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/threads/t_secret123?token=hunter2", nil)
	req.Header.Set("Authorization", "Bearer sk-live-abc")
	req.Header.Set("Cookie", "cadenza_session=cookie-value")
	req.Header.Set(spec.HeaderRequestID, "proxy-id-1")
	rec, logs := served(t, m, req)
	if rec.Header().Get(spec.HeaderRequestID) != "proxy-id-1" {
		t.Fatalf("a proxy's id must be kept: %v", rec.Header())
	}
	for _, want := range []string{"request_id=proxy-id-1", "method=GET", `route="GET /api/v1/threads/{id}"`, "status=200", "bytes=5", "duration_ms="} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %s: %s", want, logs)
		}
	}
	for _, secret := range []string{"t_secret123", "hunter2", "sk-live-abc", "cookie-value"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log leaks %s: %s", secret, logs)
		}
	}
}

func TestHandlerMakesAnIDAndQuietsProbes(t *testing.T) {
	m := NewRequests()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set(spec.HeaderRequestID, "bad id\n")
	rec, logs := served(t, m, req)
	if id := rec.Header().Get(spec.HeaderRequestID); !acceptableID(id) || id == "bad id\n" {
		t.Fatalf("id %q", id)
	}
	if logs != "" {
		t.Fatalf("a health probe logs at debug only: %s", logs)
	}
	served(t, m, httptest.NewRequest(http.MethodGet, "/nowhere", nil))
	var out bytes.Buffer
	if _, err := m.WriteTo(&out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`cadenza_http_requests_total{route="GET /healthz",status="503"} 1`,
		`cadenza_http_requests_total{route="unmatched",status="404"} 1`,
		`cadenza_http_request_duration_seconds_count{route="GET /healthz"} 1`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("metrics lack %s:\n%s", want, out.String())
		}
	}
}

func TestHistogramIsCumulative(t *testing.T) {
	m := NewRequests()
	m.Observe("r", 200, 500*time.Microsecond)
	m.Observe("r", 200, 20*time.Millisecond)
	m.Observe("r", 500, time.Minute)
	var out bytes.Buffer
	if _, err := m.WriteTo(&out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{`_bucket{route="r",le="0.001"} 1`, `_bucket{route="r",le="0.025"} 2`, `_bucket{route="r",le="30"} 2`,
		`_bucket{route="r",le="+Inf"} 3`, `_sum{route="r"} 60.0205`, `_count{route="r"} 3`,
		`# TYPE cadenza_http_request_duration_seconds histogram`} {
		if !strings.Contains(s, want) {
			t.Errorf("lacks %s:\n%s", want, s)
		}
	}
}

func TestWriteFamilies(t *testing.T) {
	var out bytes.Buffer
	err := WriteFamilies(&out, []Family{{Name: "x_up", Type: "gauge", Help: "Up.",
		Samples: []Sample{{Labels: []string{"pool", `we"ird`}, Value: 2}, {Value: 0.5}}}})
	want := "# HELP x_up Up.\n# TYPE x_up gauge\nx_up{pool=\"we\\\"ird\"} 2\nx_up 0.5\n"
	if err != nil || out.String() != want {
		t.Fatalf("%v\n%q", err, out.String())
	}
}

// The recorder keeps streams working: Flush and ResponseController reach
// the real writer.
func TestRecorderFlushes(t *testing.T) {
	rec := httptest.NewRecorder()
	r := &recorder{ResponseWriter: rec}
	if err := http.NewResponseController(r).Flush(); err != nil || !rec.Flushed || r.statusCode() != 200 {
		t.Fatalf("flush: %v %v", err, rec.Flushed)
	}
}

func BenchmarkHandler(b *testing.B) {
	m := NewRequests()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/threads/{id}", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("hello")) })
	h := Handler(mux, slog.New(slog.DiscardHandler), m)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/threads/t_1", nil)
	b.ReportAllocs()
	for b.Loop() {
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
}

// A panic is logged with the request id, counted and answered with 500
// (review of #42).
func TestHandlerRecoversPanics(t *testing.T) {
	m := NewRequests()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /boom/{id}", func(http.ResponseWriter, *http.Request) { panic("bad state") })
	var logs bytes.Buffer
	h := Handler(mux, slog.New(slog.NewTextHandler(&logs, nil)), m)
	req := httptest.NewRequest(http.MethodGet, "/boom/secret-id", nil)
	req.Header.Set(spec.HeaderRequestID, "trace-7")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
	for _, want := range []string{"msg=panic", "request_id=trace-7", `route="GET /boom/{id}"`, `panic="bad state"`, "stack="} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log lacks %s: %s", want, logs.String())
		}
	}
	if strings.Contains(logs.String(), "secret-id") {
		t.Fatal("the raw path must not be logged")
	}
	var out bytes.Buffer
	if _, err := m.WriteTo(&out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"cadenza_http_panics_total 1", `cadenza_http_requests_total{route="GET /boom/{id}",status="500"} 1`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("metrics lack %s", want)
		}
	}
	defer func() {
		if p, _ := recover().(error); !errors.Is(p, http.ErrAbortHandler) {
			t.Fatalf("ErrAbortHandler must pass through: %v", p)
		}
	}()
	mux.HandleFunc("GET /abort", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/abort", nil))
}
