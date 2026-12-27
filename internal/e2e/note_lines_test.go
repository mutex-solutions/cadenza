package e2e

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A person's note reads line by line wherever it is read: in the app, a
// version put back, a move to another server
// and as an opened file. What an agent posts itself keeps Markdown's rule.
func TestANoteReadsAsItWasTyped(t *testing.T) {
	const body = "Mutex Solutions\n12 Harbour Road\n\n- [ ] book the room\nAdded later"
	const want = "<p>Mutex Solutions<br>\n12 Harbour Road</p>\n<ul>\n<li><input disabled=\"\" type=\"checkbox\"> book the room</li>\n</ul>\n<p>Added later</p>\n"
	const joined = "<p>Mutex Solutions\n12 Harbour Road</p>\n<ul>\n<li><input disabled=\"\" type=\"checkbox\"> book the room\nAdded later</li>\n</ul>\n"
	s, b := start(t), start(t)
	var d spec.DraftOutput
	s.api("POST", "/api/v1/drafts", spec.DraftInput{Title: "Office", Body: body}, &d)
	var pub spec.PublishOutput
	s.api("POST", "/api/v1/drafts/"+d.ID+"/publish", nil, &pub)
	reads := func(on *system, id, what, html string) {
		t.Helper()
		var v spec.ThreadView
		on.api("GET", "/api/v1/threads/"+id, nil, &v)
		if got := v.Posts[len(v.Posts)-1]; got.SummaryHTML != html || got.Summary != body {
			t.Errorf("%s: reads %q from %q, want %q", what, got.SummaryHTML, got.Summary, html)
		}
	}
	reads(s, pub.ArtifactID, "the note", want)
	s.api("POST", "/api/v1/drafts", spec.DraftInput{ArtifactID: pub.ArtifactID, Title: "Office", Body: "gone"}, &d)
	s.api("POST", "/api/v1/drafts/"+d.ID+"/publish", nil, &pub)

	var back spec.PublishOutput
	s.api("POST", "/api/v1/artifacts/"+pub.ArtifactID+"/put-back", spec.PutBackInput{Version: 1, BaseVersion: 2}, &back)
	reads(s, pub.ArtifactID, "a version put back", want)

	var sent spec.ExportFileOutput
	s.api("POST", "/api/v1/artifacts/"+pub.ArtifactID+"/export", spec.ExportFileInput{}, &sent)
	var opened spec.OpenFileOutput
	s.api("POST", "/api/v1/artifact-files/open", spec.OpenFileInput{File: sent.File, Accept: true}, &opened)
	reads(s, opened.ArtifactID, "the opened file", want)

	s.mustCadenza("login", s.url)
	s.file("a.txt", []byte("a"))
	post := s.mustCadenza("post", "--title", "Mine", "--summary", body, "a.txt")
	reads(s, post["thread"].(string), "an agent's post", joined)

	s.moveAccount(b)
	reads(b, pub.ArtifactID, "the note on another server", want)
	reads(b, opened.ArtifactID, "the opened file on another server", want)
	reads(b, post["thread"].(string), "the agent's post on another server", joined)
	var v spec.ThreadView
	b.api("GET", "/api/v1/threads/"+pub.ArtifactID, nil, &v)
	for _, p := range v.Posts {
		if strings.Contains(p.SummaryHTML, "<!--") {
			t.Errorf("version %d shows the server's own mark: %q", p.Seq, p.SummaryHTML)
		}
	}
}
