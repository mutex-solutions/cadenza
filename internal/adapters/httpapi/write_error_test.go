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
