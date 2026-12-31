package observe

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// logged is a server's log and what it has so far.
func logged() (*slog.Logger, *bytes.Buffer) {
	var b bytes.Buffer
	return Log(slog.New(slog.NewTextHandler(&b, &slog.HandlerOptions{Level: slog.LevelDebug}))), &b
}

func TestEachLineOfARequestHasItsID(t *testing.T) {
	log, b := logged()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /x", func(_ http.ResponseWriter, r *http.Request) {
		log.WarnContext(r.Context(), "one")
		log.With("part", "x").WarnContext(r.Context(), "two")
		log.WarnContext(r.Context(), "three", "request_id", "its own")
		log.Warn("four")
	})
	rec := httptest.NewRecorder()
	Handler(mux, log, NewRequests()).ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))
	id := "request_id=" + rec.Header().Get(spec.HeaderRequestID)
	for line := range strings.Lines(b.String()) {
		want := 1
		if strings.Contains(line, "three") || strings.Contains(line, "four") {
			want = 0
		}
		if got := strings.Count(line, id); got != want || strings.Count(line, "request_id=") > 1 {
			t.Errorf("%q is there %d times, want %d: %s", id, got, want, line)
		}
	}
	if n := strings.Count(b.String(), "\n"); n != 5 {
		t.Errorf("%d lines, want the four and the request's:\n%s", n, b)
	}
}

func TestTheTextOfAnErrorNamesNobody(t *testing.T) {
	for said, want := range map[string]string{
		`Get "https://files.example.com/made-up/a?sig=made-up": timed out`: `Get "https://files.example.com/…": timed out`,
		"dial https://made-up:made-up@files.example.com/x":                 "dial https://files.example.com/…",
		"no answer from https://files.example.com":                         "no answer from https://files.example.com",
		"550 <made-up.ana@people.example.com> is unknown":                  "550 <(an address)> is unknown",
		"open /data/files: no such file":                                   "open /data/files: no such file",
	} {
		log, b := logged()
		log.With("err", errors.New(said)).Error("a", "error", errors.New(said), "panic", said)
		quoted := slog.String("error", want).String()
		if got := b.String(); strings.Contains(got, "made-up") || strings.Count(strings.ReplaceAll(got, `\"`, `"`), quoted[len("error="):]) != 3 {
			t.Errorf("%s\nis logged as\n%swant three times\n%s", said, got, want)
		}
	}
	log, b := logged()
	log.Error("a", "error", kernel.NotFound("made-up.pdf is gone").ForLog("a file is gone"))
	if got := b.String(); !strings.Contains(got, `error="a file is gone"`) {
		t.Errorf("logged as %s", got)
	}
	if Log(log) != log {
		t.Error("a log made for a server is made again")
	}
}
