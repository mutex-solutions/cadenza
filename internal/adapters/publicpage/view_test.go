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

// A copy's page shows files by link and draws template slots, and names
// nobody who made it; the viewer gets the same attachments.
func TestCopyView(t *testing.T) {
	c := &sharing.Copy{Slug: "s", Content: sharing.CopyContent{Title: "T"}}
	content := sharing.CopyContent{Post: library.PostView{SummaryHTML: "<p>hi</p>", Attachments: []library.AttachmentView{
		{File: &media.FileRef{SHA256: "ab", Name: "a.png", Type: "image/png"}},
		{File: &media.FileRef{SHA256: "cd", Name: "r.pdf", Type: "application/pdf"}},
		{Template: "notes", Data: json.RawMessage(`{"template":"notes","slots":[{"name":"n","block":"metrics","label":"Numbers",` +
			`"value":[{"label":"Signups","value":42}]}]}`)}}}}
	v := copyView(c, content, "/p/s", "Public copy")
	if v.By != "" || string(v.Summary) != "<p>hi</p>" || len(v.Parts) != 3 || len(v.Post) != 3 || v.Base != "/p/s" {
		t.Fatalf("view %+v", v)
	}
	if !v.Parts[0].Image || v.Parts[0].Href != "/p/s/files/ab" || v.Parts[1].Image {
		t.Fatalf("files %+v", v.Parts[:2])
	}
	if s := string(v.Parts[2].Slots); !strings.Contains(s, "Signups") || !strings.Contains(s, `<span class="value">42</span>`) {
		t.Fatalf("template slots %q", s)
	}
}

// A task list's boxes have a name for screen readers, in the summary and in a
// block; the same HTML typed as text stays text.
func TestChecksHaveANameWithoutScript(t *testing.T) {
	html := markdown.New().Render("- [x] done\n- [ ] open `<input disabled=\"\" type=\"checkbox\">`")
	data, err := json.Marshal(map[string]any{"slots": []any{map[string]any{"name": "n", "block": "text", "value": map[string]string{"md": "x", "html": html}}}})
	if err != nil {
		t.Fatal(err)
	}
	content := sharing.CopyContent{Post: library.PostView{SummaryHTML: html, Attachments: []library.AttachmentView{{Template: "note", Data: data}}}}
	v := copyView(&sharing.Copy{}, content, "/p/s", "Public copy")
	for where, got := range map[string]string{"summary": string(v.Summary), "block": string(v.Parts[0].Slots)} {
		for _, want := range []string{`checked="" disabled="" type="checkbox" lang="en" aria-label="Done">`, `<input disabled="" type="checkbox" lang="en" aria-label="To do">`} {
			if strings.Count(got, want) != 1 {
				t.Errorf("%s: want one %s in %s", where, want, got)
			}
		}
	}
}

// A public copy links to the report form with its full address and version filled in;
// without a public URL the form opens empty.
func TestReportLink(t *testing.T) {
	if got := reportLink("https://cadenza.example.com/", "/p/a b", 3); got != "/report?url=https%3A%2F%2Fcadenza.example.com%2Fp%2Fa+b&version=3" {
		t.Errorf("link = %q", got)
	}
	if got := reportLink("", "/p/abc", 3); got != "/report" {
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
	// The viewer opens the text's pictures and videos; a document stays a link.
	if len(v.Placed) != 2 || v.Placed[0].File != &red || v.Placed[1].File != &clip {
		t.Errorf("placed: %+v", v.Placed)
	}
	if len(v.Parts) != 1 || v.Parts[0].Name != "below.png" || len(v.Post) != 1 || v.Post[0].File != &below {
		t.Errorf("below the summary: %+v %+v", v.Parts, v.Post)
	}
}

// A copy that is only a text with a picture or a video still has what the
// viewer needs to open it, and draws it once.
func TestCopyPageGivesTheViewerTheTextsOwnFiles(t *testing.T) {
	for _, f := range []media.FileRef{
		{SHA256: strings.Repeat("a", 64), Name: "red.png", Type: media.TypePNG},
		{SHA256: strings.Repeat("b", 64), Name: "demo.mp4", Type: media.TypeMP4},
	} {
		c := &sharing.Copy{Content: sharing.CopyContent{Title: "T"}}
		html := library.RenderWithFiles(markdown.New(), "![It]("+f.Name+")", []media.FileRef{f})
		page := pageHTML(copyView(c, sharing.CopyContent{Post: library.PostView{SummaryHTML: html, Attachments: []library.AttachmentView{{File: &f}}}}, "/p/s", ""))
		for _, want := range []string{`<div id="cz-view" data-base="/p/s"`, `<script type="application/json" id="cz-placed">[{"index":0,"file":{"sha256":"` + f.SHA256} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: page lacks %s in %s", f.Name, want, page)
			}
		}
		if n := strings.Count(page, `src="/p/s/files/`); n != 1 {
			t.Errorf("%s: drawn %d times", f.Name, n)
		}
	}
	// Without one there is nothing for the viewer.
	page := pageHTML(copyView(&sharing.Copy{}, sharing.CopyContent{Post: library.PostView{SummaryHTML: "<p>hi</p>"}}, "/p/s", ""))
	if strings.Contains(page, "cz-placed") || strings.Contains(page, "cz-view") {
		t.Errorf("a page of text alone: %s", page)
	}
}

// Without scripts a Markdown table scrolls in its own box, in the summary
// and in a template's text, and the words "<table>" stay words.
func TestMarkdownTablesScrollInTheirOwnBox(t *testing.T) {
	html := markdown.New().Render("| A | B |\n|---|---|\n| 1 | 2 |\n\n`<table>`")
	value, err := json.Marshal(map[string]string{"html": html})
	if err != nil {
		t.Fatal(err)
	}
	content := sharing.CopyContent{Post: library.PostView{SummaryHTML: html, Attachments: []library.AttachmentView{
		{Template: "notes", Data: json.RawMessage(`{"slots":[{"name":"n","block":"text","value":` + string(value) + `}]}`)}}}}
	v := copyView(&sharing.Copy{}, content, "/p/s", "Public copy")
	for where, got := range map[string]string{"summary": string(v.Summary), "text": string(v.Parts[0].Slots)} {
		if strings.Count(got, `<div class="table"><table>`) != 1 || strings.Count(got, "</table></div>") != 1 || !strings.Contains(got, "<code>&lt;table&gt;</code>") {
			t.Errorf("%s: %s", where, got)
		}
	}
}

// Text below a picture doesn't move when it comes: every picture of a known
// size says it, in the text, on its own and in a template.
func TestPicturesSayTheirSize(t *testing.T) {
	inText := media.FileRef{SHA256: strings.Repeat("a", 64), Name: "a.png", Type: media.TypePNG, Width: 300, Height: 200}
	alone := media.FileRef{SHA256: strings.Repeat("b", 64), Name: "b.png", Type: media.TypePNG, Width: 40, Height: 30}
	html := library.RenderWithFiles(markdown.New(), "![A](a.png)", []media.FileRef{inText, alone})
	v := copyView(&sharing.Copy{}, sharing.CopyContent{Post: library.PostView{SummaryHTML: html, Attachments: []library.AttachmentView{
		{File: &inText}, {File: &alone},
		{Template: "t", Data: json.RawMessage(`{"template":"t","slots":[{"name":"i","block":"image","label":"I","value":{"file":{"sha256":"cc","name":"c.webp","width":7,"height":9}}}]}`)},
	}}}, "/p/s", "Public copy")
	v.Copy = &sharing.Copy{}
	var b strings.Builder
	writeCopy(&b, v)
	got, _, _ := strings.Cut(b.String(), `<script type="application/json"`)
	_, after, _ := strings.Cut(b.String(), `id="cz-fallback"`)
	for _, want := range []string{`alt="A" width="300" height="200">`, `alt="b.png" width="40" height="30">`, `alt="c.webp" width="7" height="9">`} {
		if !strings.Contains(got+after, want) {
			t.Errorf("no %s in %s", want, got+after)
		}
	}
}

func TestCopyDrawing(t *testing.T) {
	content := sharing.CopyContent{Kind: "drawing", Post: library.PostView{SummaryHTML: "<p>Checkout</p>", Attachments: []library.AttachmentView{
		{File: &media.FileRef{Type: "image/webp", SHA256: "pic"}}, {File: &media.FileRef{Name: "flow.excalidraw", SHA256: "source"}},
	}}}
	v := copyView(&sharing.Copy{Content: content}, content, "/p/s", "")
	if v.Summary != "" || len(v.Parts) != 1 || v.Parts[0].Name != "Checkout" {
		t.Error("drawing labels should be alternative text, not a paragraph")
	}
	if len(v.Parts) != 1 || !v.Parts[0].Image || v.Parts[0].Href != "/p/s/files/pic" || len(v.Post) != 1 {
		t.Error("expected only the drawing picture with and without the viewer")
	}
	if html := pageHTML(v); strings.Contains(html, "<script") || !strings.Contains(html, `<img src="/p/s/files/pic"`) {
		t.Error("public drawing should be an image without scripts")
	}
	if pageHTML(v) != referencePage(t, v) {
		t.Error("public drawing differs from the template")
	}
	v.Live = "copy"
	if !strings.Contains(pageHTML(v), `data-copy="copy"`) || !strings.Contains(pageHTML(v), "viewer-page.js") {
		t.Error("a personal copy must still follow withdrawals")
	}
}

func TestCopyDrawingWithoutPicture(t *testing.T) {
	content := sharing.CopyContent{Kind: "drawing", Post: library.PostView{SummaryHTML: "<p>Checkout</p>", Attachments: []library.AttachmentView{
		{File: &media.FileRef{Name: "flow.excalidraw", SHA256: "source"}},
	}}}
	v := copyView(&sharing.Copy{Content: content}, content, "/p/s", "")
	if len(v.Post)+len(v.Parts) != 0 || !strings.Contains(string(v.Summary), "The picture of this drawing isn't here yet. Try again later.") || !strings.Contains(string(v.Summary), "Checkout") {
		t.Errorf("expected a notice for the reader and the words instead of a file card, got %s", v.Summary)
	}
	if strings.Contains(string(v.Summary), "on the web") || strings.Contains(string(v.Summary), "changed") {
		t.Errorf("the reader of a copy has no web app to open it in and saw no earlier version: %s", v.Summary)
	}
}

// In dark the picture gets the editor's own dark colours. A photo inside would become a negative, so that drawing stays light.
func TestCopyDrawingInDark(t *testing.T) {
	const drawn = `<main class="drawn">`
	show := func(inside ...media.DrawingImage) string {
		content := sharing.CopyContent{Kind: "drawing", Post: library.PostView{Attachments: []library.AttachmentView{
			{File: &media.FileRef{Type: "image/png", SHA256: "pic"}},
			{File: &media.FileRef{Name: "flow.excalidraw", SHA256: "source", Drawing: &media.DrawingPictures{Inside: inside}}},
		}}}
		v := copyView(&sharing.Copy{Content: content}, content, "/p/s", "")
		page := pageHTML(v)
		if page != referencePage(t, v) {
			t.Error("the page differs from the template")
		}
		return page
	}
	if !strings.Contains(show(), drawn) {
		t.Error("the drawing isn't marked for dark")
	}
	if strings.Contains(show(media.DrawingImage{SHA256: "photo"}), drawn) {
		t.Error("a drawing with a photo inside would show it as a negative")
	}
	_, dark, _ := strings.Cut(style, "@media (prefers-color-scheme:dark)")
	if !strings.Contains(dark, ".drawn img,img.drawn{filter:invert(93%) hue-rotate(180deg)") {
		t.Error("dark doesn't turn a marked drawing dark")
	}
}

func TestInlineDrawingPicture(t *testing.T) {
	content := sharing.CopyContent{Kind: "canvas", Post: library.PostView{SummaryHTML: `<p>First</p><img src="cadenza-file:source" alt="Map"><p>Last</p>`, Attachments: []library.AttachmentView{
		{File: &media.FileRef{Name: "map.excalidraw", SHA256: "source"}}, {File: &media.FileRef{Name: "drawing-source.webp", Type: "image/webp", SHA256: "pic"}},
	}}}
	v := copyView(&sharing.Copy{Content: content}, content, "/p/s", "")
	if !strings.Contains(string(v.Summary), `<img class="drawn" src="/p/s/files/pic"`) || len(v.Post)+len(v.Parts) != 0 || len(v.Placed) != 1 {
		t.Errorf("expected a single inline picture, got %s", v.Summary)
	}
}

func TestCustomBlockInsideNote(t *testing.T) {
	f := &media.FileRef{SHA256: "ab", Name: "week.html", Type: media.TypeHTML, Block: &media.BlockUse{Name: "week", Version: 1, Data: json.RawMessage(`{"title":"<Hello>"}`)}}
	content := sharing.CopyContent{Post: library.PostView{SummaryHTML: `<p>Before <img src="cadenza-file:ab" alt="Week"> after</p>`, Attachments: []library.AttachmentView{{File: f}}}}
	v := copyView(&sharing.Copy{}, content, "/p/s", "Public copy")
	if len(v.Post) != 1 || !strings.Contains(string(v.Summary), `<span data-cz-block="ab">title: &lt;Hello&gt;</span>`) {
		t.Fatalf("inline block: %s, viewer files: %d", v.Summary, len(v.Post))
	}
	content.Post.SummaryHTML = ""
	v = copyView(&sharing.Copy{}, content, "/p/s", "Public copy")
	if len(v.Parts) != 1 || !strings.Contains(string(v.Parts[0].Slots), "title: &lt;Hello&gt;") {
		t.Fatalf("attached block: %+v", v.Parts)
	}
}

// The words of a drawing name its picture, an @ in one piece with its word.
func TestADrawingsPictureKeepsAnAtWithItsWord(t *testing.T) {
	picture := library.AttachmentView{File: &media.FileRef{SHA256: "ab", Name: "a.png", Type: "image/png"}}
	content := sharing.CopyContent{Kind: "drawing", Post: library.PostView{SummaryHTML: markdown.New().Render("for \\@mai"), Attachments: []library.AttachmentView{picture}}}
	if v := copyView(&sharing.Copy{}, content, "/p/s", ""); len(v.Post) != 1 || v.Post[0].File.Name != "for @mai" {
		t.Errorf("the picture is %+v", v.Post)
	}
}
