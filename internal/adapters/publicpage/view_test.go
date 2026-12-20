package publicpage

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A copy's page shows files by link and draws template slots, with who
// made it and who sent it; the viewer gets the same attachments.
func TestCopyView(t *testing.T) {
	c := &sharing.Copy{Slug: "s", SentBy: "Claude Code", Content: sharing.CopyContent{Title: "T", Author: "Ana"}}
	content := sharing.CopyContent{Post: library.PostView{SummaryHTML: "<p>hi</p>", Attachments: []library.AttachmentView{
		{File: &media.FileRef{SHA256: "ab", Name: "a.png", Type: "image/png"}},
		{File: &media.FileRef{SHA256: "cd", Name: "r.pdf", Type: "application/pdf"}},
		{Template: "notes", Data: json.RawMessage(`{"template":"notes","slots":[{"name":"n","block":"metrics","label":"Numbers",` +
			`"value":[{"label":"Signups","value":42}]}]}`)}}}}
	v := copyView(c, content, "/p/s", "Public copy")
	if v.By != "Ana, sent by Claude Code" || string(v.Summary) != "<p>hi</p>" || len(v.Parts) != 3 || len(v.Post) != 3 || v.Base != "/p/s" {
		t.Fatalf("view %+v", v)
	}
	if !v.Parts[0].Image || v.Parts[0].Href != "/p/s/files/ab" || v.Parts[1].Image {
		t.Fatalf("files %+v", v.Parts[:2])
	}
	if s := string(v.Parts[2].Slots); !strings.Contains(s, "Signups") || !strings.Contains(s, `<span class="value">42</span>`) {
		t.Fatalf("template slots %q", s)
	}
}

// A public copy links to the report form with its full address filled in;
// without a public URL the form opens empty.
func TestReportLink(t *testing.T) {
	if got := reportLink("https://cadenza.example.com/", "/p/a b"); got != "/report?url=https%3A%2F%2Fcadenza.example.com%2Fp%2Fa+b" {
		t.Errorf("link = %q", got)
	}
	if got := reportLink("", "/p/abc"); got != "/report" {
		t.Errorf("without a public URL: %q", got)
	}
}
