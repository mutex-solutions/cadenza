// Text is for the terminal; JSON keeps the full structured request record.

package app

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/observe"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestTextLog(t *testing.T) {
	var b bytes.Buffer
	log := Config{LogLevel: "warn"}.Logger(&b)
	log.Info("not shown")
	h := log.With("job", "sync").WithGroup("server").Handler()
	at := time.Date(2026, 12, 21, 8, 9, 10, 0, time.UTC)
	for _, level := range []slog.Level{slog.LevelWarn, slog.LevelError} {
		r := slog.NewRecord(at, level, "could not connect", 0)
		r.AddAttrs(slog.Group("peer", "name", "home server"), slog.Int("attempt", 2))
		if err := h.Handle(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	const line = `  could not connect job=sync server.peer.name="home server" server.attempt=2` + "\n"
	if want := "08:09:10  WARN " + line + "08:09:10  ERROR" + line; b.String() != want {
		t.Fatalf("text = %q, want %q", b.String(), want)
	}
}

func TestTextLogColourAndEscaping(t *testing.T) {
	var b bytes.Buffer
	h := newTextLog(&b, slog.LevelDebug)
	if h.colour {
		t.Fatal("a buffer is not a terminal")
	}
	h.colour = true
	slog.New(h).Info("hello\nworld", "name", "\x1b[31m")
	if !strings.HasSuffix(b.String(), "\x1b[36mINFO \x1b[0m  \"hello\\nworld\"\x1b[2m name=\"\\x1b[31m\"\x1b[0m\n") {
		t.Fatalf("terminal log = %q", b.String())
	}
}

func TestRequestFormats(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	for _, format := range []string{"text", "json"} {
		var b bytes.Buffer
		log := Config{LogFormat: format, LogLevel: "info"}.Logger(&b)
		h := observe.Handler(mux, log, observe.NewRequests())
		r := httptest.NewRequest(http.MethodGet, "/items/private-id?key=private-key", nil)
		r.Header.Set(spec.HeaderRequestID, "trace-7")
		h.ServeHTTP(httptest.NewRecorder(), r)
		line := b.String()
		if strings.Contains(line, "private-") || strings.Contains(line, "\x1b") || strings.Count(line, "\n") != 1 {
			t.Fatalf("unsafe log line: %q", line)
		}
		if format == "text" {
			if !strings.Contains(line, "  INFO   GET /items/{id}  404  ") || !strings.HasSuffix(line, "ms request_id=trace-7\n") || strings.Contains(line, "bytes=") {
				t.Fatalf("request line = %q", line)
			}
			continue
		}
		checkRequestJSON(t, b.Bytes())
	}
}

func checkRequestJSON(t *testing.T, line []byte) {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal(line, &fields); err != nil || fields["msg"] != "request" || fields["method"] != "GET" || fields["route"] != "GET /items/{id}" ||
		fields["status"] != float64(404) || fields["request_id"] != "trace-7" || fields["bytes"] != float64(0) || fields["duration_ms"] == nil {
		t.Fatalf("JSON log = %q", line)
	}
}
