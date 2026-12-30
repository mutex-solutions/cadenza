// Request cancellation is not a server failure, even inside a storage error.
package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestWriteErrLogsCancellationOnlyAtDebug(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	w := httptest.NewRecorder()
	w.Header().Set(spec.HeaderRequestID, "req1")
	writeErr(w, log, kernel.Internal(context.Canceled, "read account"))
	if w.Body.Len() != 0 || !strings.Contains(logs.String(), "level=DEBUG") ||
		strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "request_id=req1") {
		t.Errorf("canceled request: body %q, logs %s", w.Body, logs.String())
	}

	logs.Reset()
	w = httptest.NewRecorder()
	writeErr(w, log, kernel.Internal(errors.New("storage failed"), "read account"))
	if w.Code != http.StatusInternalServerError || !strings.Contains(logs.String(), "level=ERROR") {
		t.Errorf("storage failure: status %d, logs %s", w.Code, logs.String())
	}
}

// A database that is away answers 503 with its reason, and the log has the
// cause, which the answer leaves out.
func TestWriteErrSaysThatTheDatabaseIsAway(t *testing.T) {
	var logs bytes.Buffer
	away := kernel.Unavailable("the server's database is not available right now").WithFix("try again shortly").WithReason(kernel.ReasonDatabaseAway)
	away.Err = errors.New("dial tcp 10.0.0.5:5432: connection refused")
	w := httptest.NewRecorder()
	writeErr(w, slog.New(slog.NewTextHandler(&logs, nil)), away)
	body := w.Body.String()
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(body, `"kind":"unavailable"`) ||
		!strings.Contains(body, `"reason":"database_away"`) || strings.Contains(body, "10.0.0.5") {
		t.Errorf("status %d, body %s", w.Code, body)
	}
	if s := logs.String(); !strings.Contains(s, "level=WARN") || !strings.Contains(s, "10.0.0.5") {
		t.Errorf("logs %s", s)
	}
}
