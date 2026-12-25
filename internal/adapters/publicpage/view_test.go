package publicpage

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/markdown"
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

// Files the summary shows are drawn there, under the page's own address, and
// not again below; a file that is not the copy's gets no link at all.
func TestCopyViewPlacesInlineFiles(t *testing.T) {
	red := media.FileRef{SHA256: strings.Repeat("a", 64), Name: "red.png", Type: media.TypePNG}
	pdf := media.FileRef{SHA256: strings.Repeat("b", 64), Name: "r&d.pdf", Type: media.TypePDF}
	below := media.FileRef{SHA256: strings.Repeat("c", 64), Name: "below.png", Type: media.TypePNG}
	clip := media.FileRef{SHA256: strings.Repeat("e", 64), Name: "demo.mp4", Type: media.TypeMP4}
	foreign := media.FileRef{SHA256: strings.Repeat("d", 64), Name: "secret.png", Type: media.TypePNG}
	html := library.RenderWithFiles(markdown.New(), `Here ![the "red" 1 < 2](red.png "title") and ![x](r&d.pdf) and ![only words](secret.png) and ![clip](demo.mp4)`+
		"\n\n`<img src=\"cadenza-file:x\" alt=\"y\">`", []media.FileRef{red, pdf, below, foreign, clip})
	content := sharing.CopyContent{Post: library.PostView{SummaryHTML: html, Attachments: []library.AttachmentView{
		{File: &red}, {File: &pdf}, {File: &below}, {File: &clip}}}}
	v := copyView(&sharing.Copy{}, content, "/p/s", "Public copy")
	got := string(v.Summary)
	for _, want := range []string{
		`Here <img src="/p/s/files/` + red.SHA256 + `" alt="the &quot;red&quot; 1 &lt; 2"> and`,
		`<a href="/p/s/files/` + pdf.SHA256 + `" rel="noopener">r&amp;d.pdf</a> and only words and <video src="/p/s/files/` + clip.SHA256 + `" controls playsinline preload="metadata" aria-label="demo.mp4"></video>` +
			` <a href="/p/s/files/` + clip.SHA256 + `" rel="noopener">demo.mp4</a></p>`,
		`&lt;img src=&quot;cadenza-file:x&quot;`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("summary lacks %s in %s", want, got)
		}
	}
	if strings.Contains(got, foreign.SHA256) || strings.Contains(got, `src="cadenza-file:`) {
		t.Errorf("summary names a file that is not the copy's: %s", got)
	}
	if len(v.Parts) != 1 || v.Parts[0].Name != "below.png" || len(v.Post) != 1 || v.Post[0].File != &below {
		t.Errorf("below the summary: %+v %+v", v.Parts, v.Post)
	}
}
