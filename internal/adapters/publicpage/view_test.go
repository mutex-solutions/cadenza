package publicpage

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A copy's page shows files by link and template data as plain text only,
// with who made it and who sent it.
func TestCopyView(t *testing.T) {
	c := &sharing.Copy{Slug: "s", SentBy: "Claude Code", Content: sharing.CopyContent{Title: "T", Author: "Ana",
		Post: library.PostView{SummaryHTML: "<p>hi</p>", Attachments: []library.AttachmentView{
			{File: &media.FileRef{SHA256: "ab", Name: "a.png", Type: "image/png"}},
			{File: &media.FileRef{SHA256: "cd", Name: "r.pdf", Type: "application/pdf"}},
			{Template: "notes", Data: json.RawMessage(`{"text":{"html":"<script>x</script>Hello","md":"Hello"},"sha256":"ab"}`)}}}}}
	v := copyView(c, "/p/s", "Public copy")
	if v.By != "Ana, sent by Claude Code" || string(v.Summary) != "<p>hi</p>" || len(v.Parts) != 3 {
		t.Fatalf("view %+v", v)
	}
	if !v.Parts[0].Image || v.Parts[0].Href != "/p/s/files/ab" || v.Parts[1].Image {
		t.Fatalf("files %+v", v.Parts[:2])
	}
	text := strings.Join(v.Parts[2].Lines, "\n")
	if strings.Contains(text, "<script") || !strings.Contains(text, "Hello") || strings.Contains(text, "ab") {
		t.Fatalf("template text %q", text)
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
