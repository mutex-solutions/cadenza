package cli

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestTransfersRequireHTTPFileLinks(t *testing.T) {
	a := &App{Cwd: t.TempDir(), HTTP: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		t.Errorf("sent %s for invalid file link", r.Method)
		return &http.Response{StatusCode: 400, Body: http.NoBody}, nil
	})}}
	c := client{a: a}
	open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("x")), nil }
	for _, link := range []string{"file:///notes", "/relative", "https://user@store.example/notes"} {
		if err := c.put(t.Context(), spec.Upload{URL: link}, open, 1); err == nil {
			t.Error("accepted upload link")
		}
		if _, err := a.download(t.Context(), link, a.Cwd, "note", ""); err == nil {
			t.Error("accepted download link")
		}
	}
	if err := c.put(t.Context(), spec.Upload{URL: "https://store.example/notes", Method: http.MethodPatch}, open, 1); err == nil {
		t.Error("accepted a non-PUT upload")
	}
}
