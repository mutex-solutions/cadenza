package sharing

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type mark struct{}

func (mark) Render(md string) string { return "<p>here: " + md + "</p>" }

// A copy's page content has its template markdown rendered on this server;
// files stay and data that isn't a View is dropped.
func TestReadableRendersTemplateMarkdownHere(t *testing.T) {
	s := &Service{d: Deps{Renderer: mark{}}}
	c := &Copy{KeyID: "k_remote", Content: CopyContent{Title: "T", Post: library.PostView{Attachments: []library.AttachmentView{
		{File: &media.FileRef{SHA256: "ab", Name: "a.png"}},
		{Template: "t", Data: json.RawMessage(`{"template":"t","slots":[{"name":"a","block":"text","label":"A","value":{"md":"x","html":"<script>"}}]}`)},
		{Template: "t", Data: json.RawMessage(`"not a view"`)}}}}}
	got := s.Readable(c)
	a := got.Post.Attachments
	if len(a) != 3 || a[0].File == nil || !strings.Contains(string(a[1].Data), `<p>here: x</p>`) || strings.Contains(string(a[1].Data), "<script") ||
		a[2].Data != nil {
		t.Fatalf("readable %+v", a)
	}
	if strings.Contains(string(c.Content.Post.Attachments[1].Data), "here") {
		t.Fatal("the stored copy changed")
	}
}

// A copy carries every page, also folded parts; its HTML is made here and a
// page map that does not fit is dropped without losing a part.
func TestReadableKeepsPages(t *testing.T) {
	s := &Service{d: Deps{Renderer: mark{}}}
	view := func(pages string) json.RawMessage {
		return json.RawMessage(`{"template":"@pages","version":1,"slots":[` +
			`{"name":"intro","block":"text","label":"Start","value":{"md":"x","html":"<script>"}},` +
			`{"name":"risks","block":"text","label":"Plan / Risks","heading":"Risks","folded":true,"value":{"md":"y","html":"<script>"}}],` +
			`"pages":` + pages + `}`)
	}
	for _, pages := range []string{`"plan"`, `[{"id":"start","title":"Start","slots":"intro"}]`} {
		odd := &Copy{Content: CopyContent{Post: library.PostView{Attachments: []library.AttachmentView{{Template: "@pages", Data: view(pages)}}}}}
		if got := string(s.Readable(odd).Post.Attachments[0].Data); !strings.Contains(got, "<p>here: x</p>") || !strings.Contains(got, "<p>here: y</p>") {
			t.Errorf("a map of the wrong type took the content with it: %s", got)
		}
	}
	c := &Copy{KeyID: "k_remote", Content: CopyContent{Title: "T", Post: library.PostView{Attachments: []library.AttachmentView{
		{Template: "@pages", Data: view(`[{"id":"start","title":"Start","slots":["intro"]},{"id":"plan","title":"Plan","slots":["risks"]}]`)},
		{Template: "@pages", Data: view(`[{"id":"start","title":"Start","slots":["intro","nowhere"]},{"id":"plan","title":"<b>","slots":["intro"]}]`)}}}}}
	a := s.Readable(c).Post.Attachments
	good, bad := string(a[0].Data), string(a[1].Data)
	var shown struct{ Pages []template.Page }
	if err := json.Unmarshal(a[0].Data, &shown); err != nil {
		t.Fatal(err)
	}
	want := []template.Page{{ID: "start", Title: "Start", Slots: []string{"intro"}}, {ID: "plan", Title: "Plan", Slots: []string{"risks"}}}
	if !reflect.DeepEqual(shown.Pages, want) ||
		!strings.Contains(good, `"folded":true`) || !strings.Contains(good, "<p>here: y</p>") || strings.Contains(good, "<script") {
		t.Errorf("a copy must keep its pages and folded parts: %s", good)
	}
	if strings.Contains(bad, `"pages"`) || strings.Contains(bad, `"folded"`) || !strings.Contains(bad, "<p>here: x</p>") || !strings.Contains(bad, "<p>here: y</p>") {
		t.Errorf("a map that does not fit goes, every part stays: %s", bad)
	}
}

// A stored copy with more than anything written here still opens: the parts
// over a bound, and the filled templates over their number, give way to a
// sentence, and so does one whose text is too much once it is laid out.
func TestReadableLeavesOutWhatIsTooLarge(t *testing.T) {
	const said = "This part is too large to show here."
	filled := func(value string) library.AttachmentView {
		return library.AttachmentView{Template: "t", Data: json.RawMessage(`{"template":"t","slots":[{"name":"a","block":"list","label":"A","value":[` +
			value + `]},{"name":"b","block":"text","label":"B","value":{"md":"beside"}}]}`)}
	}
	long := string(readAll(mark{}, filled(strings.Repeat(`"x",`, 5000)+`"x"`))[0].Data)
	if !strings.Contains(long, said) || !strings.Contains(long, "here: beside") || strings.Contains(long, "here: x") {
		t.Errorf("a list that is too long: %.300s", long)
	}
	many := make([]library.AttachmentView, library.MaxAttachments+5)
	for i := range many {
		many[i] = filled(`"x"`)
	}
	got := readAll(mark{}, many...)
	if n := len(got); n != library.MaxAttachments+1 || !strings.Contains(string(got[n-1].Data), said) || strings.Contains(string(got[n-2].Data), said) {
		t.Errorf("%d filled templates, the last %s", n, got[n-1].Data)
	}
	if wide := string(readAll(wideMark{}, filled(strings.Repeat(`"x",`, 40)+`"x"`))[0].Data); !strings.Contains(wide, said) || len(wide) > 10<<20 {
		t.Errorf("a view of too much HTML: %d bytes, %.200s", len(wide), wide)
	}
}

func readAll(r library.Renderer, a ...library.AttachmentView) []library.AttachmentView {
	s := &Service{d: Deps{Renderer: r}}
	return s.Readable(&Copy{KeyID: "k", Content: CopyContent{Post: library.PostView{Attachments: a}}}).Post.Attachments
}

// Files count like filled templates, on the page and in the app. An opened
// drawing has its photos beside them.
func TestReadableShowsAsManyFilesAsAnArtifactHas(t *testing.T) {
	files := make([]library.AttachmentView, 100)
	for i := range files {
		files[i] = library.AttachmentView{Index: i, File: &media.FileRef{SHA256: "ab", Name: "a.png", Type: media.TypePNG}}
	}
	got := readAll(mark{}, files...)
	if n := len(got); n != library.MaxAttachments+1 || got[n-2].File == nil || !strings.Contains(string(got[n-1].Data), "This part is too large") {
		t.Errorf("%d files, the last %+v", n, got[n-1])
	}
	app := (&Service{}).viewable(&Copy{KeyID: "k", Content: CopyContent{Post: library.PostView{Attachments: files}}})
	if n := len(app.Post.Attachments); n != library.MaxAttachments {
		t.Errorf("the app is given %d files", n)
	}
	files[1].File = &media.FileRef{SHA256: "cd", Name: "map.excalidraw", Type: media.TypeOctetStream}
	if got = readAll(mark{}, files[:22]...); len(got) != 22 || got[21].File == nil {
		t.Errorf("an opened drawing shows %d files", len(got))
	}
}

// The name of a filled template that a copy stored with signs nobody sees is
// shown as a clean line, on the page and in the app.
func TestReadableShowsATemplatesNameClean(t *testing.T) {
	stored := library.AttachmentView{Template: "re\u202eport\u200b", Data: json.RawMessage(`{"template":"t","slots":[{"name":"a","block":"text","label":"A","value":{"md":"x"}}]}`)}
	if got := readAll(mark{}, stored); len(got) != 1 || got[0].Template != "report" {
		t.Errorf("the page names it %+q", got[0].Template)
	}
	app := (&Service{}).viewable(&Copy{KeyID: "k", Content: CopyContent{Post: library.PostView{Attachments: []library.AttachmentView{stored}}}})
	if got := app.Post.Attachments; len(got) != 1 || got[0].Template != "report" {
		t.Errorf("the app is given the name %+q", got[0].Template)
	}
}

// wideMark is a renderer whose HTML is far longer than its Markdown.
type wideMark struct{}

func (wideMark) Render(md string) string {
	if md == "x" {
		return strings.Repeat("y", 1<<20)
	}
	return md
}

type countedMarkdown struct{ calls int }

func (r *countedMarkdown) Render(md string) string { r.calls++; return mark{}.Render(md) }

func TestReadableDrawsRepeatedListTextOnce(t *testing.T) {
	r := &countedMarkdown{}
	s := &Service{d: Deps{Renderer: r}}
	data := json.RawMessage(`{"template":"t","slots":[{"name":"a","block":"list","value":[` + strings.Repeat(`"one","two",`, 49) + `"one","two"]}]}`)
	c := &Copy{Content: CopyContent{Post: library.PostView{Attachments: []library.AttachmentView{{Template: "t", Data: data}}}}}
	got := string(s.Readable(c).Post.Attachments[0].Data)
	if r.calls != 2 || strings.Count(got, "here: one") != 50 || strings.Count(got, "here: two") != 50 {
		t.Errorf("drew %d times for two different items", r.calls)
	}
}
