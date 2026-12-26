package httpapi_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// An answer has <, > and & as they are: an agent copies a template's start
// page and the command in a fix from it.
func TestAnswersHaveNoHTMLEscapes(t *testing.T) {
	w := newWorld(t)
	for path, want := range map[string]string{"/api/v1/templates/web-page": "<!doctype html>", "/api/v1/templates/a&b": "a&b"} {
		req, err := http.NewRequest("GET", w.home.srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+w.agent)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if !strings.Contains(string(body), want) || strings.Contains(string(body), `\u003c`) || strings.Contains(string(body), `\u0026`) {
			t.Errorf("%s: %.200s", path, body)
		}
	}
}
