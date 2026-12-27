package e2e

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A page a person makes from a template reads as it was typed, in the preview
// and wherever it goes. What an agent fills in keeps Markdown's rule, also
// after a person changed another field of its page.
func TestAPageReadsAsItWasTyped(t *testing.T) {
	const typed = `{"symptom":"Row one\nRow two","cause":"Left\nalone"}`
	const lines, joined = "Row one<br>\\nRow two", "Left\\nalone"
	s, b := start(t), start(t)
	view := func(on *system, id string) string {
		t.Helper()
		var v spec.ThreadView
		on.api("GET", "/api/v1/threads/"+id, nil, &v)
		return string(v.Posts[len(v.Posts)-1].Attachments[0].Data)
	}
	has := func(what, got string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: want %q in %s", what, w, got)
			}
		}
	}
	var preview spec.PagePreview
	s.api("POST", "/api/v1/pages/preview", spec.PagePreviewInput{Template: "bug-fix", Data: json.RawMessage(typed)}, &preview)
	has("the preview", string(preview.View), lines)
	var made spec.PublishOutput
	s.api("POST", "/api/v1/artifacts/pages", spec.PageNewInput{Template: "bug-fix", Title: "Rows", Data: json.RawMessage(typed)}, &made)
	has("the page", view(s, made.ArtifactID), lines, "Left<br>\\nalone")

	var sent spec.ExportFileOutput
	s.api("POST", "/api/v1/artifacts/"+made.ArtifactID+"/export", spec.ExportFileInput{}, &sent)
	var opened spec.OpenFileOutput
	s.api("POST", "/api/v1/artifact-files/open", spec.OpenFileInput{File: sent.File, Accept: true}, &opened)
	has("the opened file", view(s, opened.ArtifactID), lines)

	s.mustCadenza("login", s.url)
	id := s.mustCadenza("post", "--title", "Agent's", "--template", "bug-fix", "--data", typed)["thread"].(string)
	has("an agent's page", view(s, id), "Row one\\nRow two", joined)
	s.api("POST", "/api/v1/artifacts/"+id+"/page", spec.PageSaveInput{BaseVersion: 1,
		Data: json.RawMessage(`{"symptom":"Row one\nRow two\nRow three","cause":"Left\nalone"}`)}, nil)
	has("an agent's page a person changed", view(s, id), lines+"<br>\\nRow three", joined)

	s.moveAccount(b)
	has("the page on another server", view(b, made.ArtifactID), lines)
	has("the opened file on another server", view(b, opened.ArtifactID), lines)
	has("the agent's page on another server", view(b, id), lines+"<br>\\nRow three", joined)
}
