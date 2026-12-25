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
