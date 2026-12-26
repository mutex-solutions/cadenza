// A post counts placements, not uploads, including text that needs a note.
package cli

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestAttachmentLimitIncludesTemplateAndNote(t *testing.T) {
	a, _, _ := fakeApp(t)
	must(t, os.WriteFile(filepath.Join(a.Cwd, "x.html"), []byte("<p>page</p>"), 0o600))
	must(t, os.WriteFile(filepath.Join(a.Cwd, "x.md"), []byte(strings.Repeat("m", spec.MaxSummary+1)), 0o600))
	calls := 0
	a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		_, _ = io.Copy(io.Discard, r.Body)
		calls++
		return agentResponse(`{}`), nil
	})}
	args := []string{"--title", "Review", "--template", "note", "--data", `{"body":"hello"}`, "x.md"}
	for range 19 {
		args = append(args, "x.html")
	}
	f, err := parseCommandFlags("post", args)
	must(t, err)
	_, _, cleanup, err := a.buildShow(t.Context(), &client{a: a, server: "https://example.test"}, f, nil)
	defer cleanup()
	if err == nil || calls != 0 {
		t.Fatalf("21 attachments: %d requests, error %v", calls, err)
	}
}
