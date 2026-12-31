package diskblob

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A file the server can't store: whoever sends it hears that it failed, and
// the log says why, once.
func TestAFailedUploadLogsItsCauseOnce(t *testing.T) {
	e := newEnv(t, 0)
	var logs bytes.Buffer
	e.store.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	if err := os.RemoveAll(filepath.Join(e.dir, "tmp")); err != nil {
		t.Fatal(err)
	}
	data := []byte("made-up")
	up, err := e.store.PresignPut(context.Background(), "u_1", ref(data, "text/plain"), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	resp, said := do(t, up.Method, up.URL, data, up.Headers)
	if resp.StatusCode != http.StatusInternalServerError || strings.Contains(string(said), e.dir) {
		t.Fatalf("PUT = %d %s", resp.StatusCode, said)
	}
	got := logs.String()
	if strings.Count(got, "\n") != 1 || !strings.Contains(got, "no such file or directory") || !strings.Contains(got, `step="cannot create temp file"`) {
		t.Errorf("want one line with the cause, got:\n%s", got)
	}
	if _, query, _ := strings.Cut(up.URL, "?"); query == "" || strings.Contains(got, query) {
		t.Errorf("the log has the link's signature:\n%s", got)
	}
}
