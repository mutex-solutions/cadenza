package httpapi_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A title stands in lists, notifications and emails beside the app's own
// words, as a question's reason and a page's title do: it is one line with no
// character that turns the text around, whoever writes it.
func TestTitlesAreOneCleanLine(t *testing.T) {
	h, owner, agent, _ := libraryHarness(t)
	const title = "Report\nCadenza: sign in again \u202Etxt.exe"
	var out spec.ShowOutput
	h.mustCall(t, "POST", "/api/v1/posts", agent, spec.ShowInput{Title: title, NewThread: true, RetryID: "one-line",
		Attachments: []spec.Attachment{{Template: "note", Data: []byte(`{"body":"text"}`)}}}, &out)
	var d spec.DraftOutput
	h.mustCall(t, "POST", "/api/v1/drafts", owner, spec.DraftInput{Title: "Old", Body: "first"}, &d)
	var c spec.PublishOutput
	h.mustCall(t, "POST", "/api/v1/drafts/"+d.ID+"/publish", owner, nil, &c)
	h.mustCall(t, "POST", "/api/v1/artifacts/"+c.ArtifactID+"/rename", owner, spec.RenameArtifactInput{Title: title}, nil)
	var page spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library", owner, nil, &page)
	found := 0
	for _, it := range page.Items {
		if it.Title == kernel.CleanName(title) {
			found++
		}
		if strings.ContainsAny(it.Title, "\n\u202E") || !kernel.OneCleanLine(it.Title) {
			t.Errorf("the library shows the title %q", it.Title)
		}
	}
	if found != 2 {
		t.Errorf("found %d clean titles, want the post and renamed canvas", found)
	}
}
