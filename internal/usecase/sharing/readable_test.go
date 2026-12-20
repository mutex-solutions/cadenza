package sharing

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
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
