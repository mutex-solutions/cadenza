package httpapi_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Another server sends a copy of a page with a filled block. What it says
// about the block is not trusted: a picture it never uploaded, a file of
// somebody on this server, a page as a picture and a record no server could
// have written are refused, and no copy hands out a file it was not sent.
func TestReviewIncomingCopyOfABlockIsChecked(t *testing.T) {
	w := newTogether(t)
	var key spec.HostKeyOutput
	w.mustCall(t, "POST", "/api/v1/host-keys", w.maiToken, spec.HostKeyInput{Label: "Other server"}, &key)
	_, secret := w.sharedNote(t, w.anaToken, "Private")
	n := 0
	put := func(name, typ, body string) media.FileRef {
		f := media.FileRef{Name: name, Type: typ, Size: int64(len(body)), SHA256: sha(body)}
		w.mustCall(t, "POST", "/api/v1/incoming/uploads", key.Key, spec.UploadRequest{Files: []media.FileRef{f}}, nil)
		w.Blobs.Put(f.SHA256, []byte(body))
		return f
	}
	send := func(inView bool, change func(b *media.BlockUse)) string {
		n++
		word := fmt.Sprint("copy ", n)
		page := put("weekly-numbers-1.block.html", media.TypeHTML, "<b>"+word+"</b>")
		page.Block = &media.BlockUse{Name: "weekly-numbers", Version: 1, Data: json.RawMessage(`{"title":"` + word + `"}`),
			Pictures: []media.DrawingImage{put("shot.png", media.TypePNG, "png of "+word).DrawingImage()}}
		change(page.Block)
		at := spec.AttachmentView{File: &page}
		if inView {
			view, _ := json.Marshal(map[string]any{"template": "@pages", "version": 1, "slots": []any{map[string]any{"name": "b1", "block": "webpage", "label": "", "value": map[string]any{"file": page}}},
				"pages": []any{map[string]any{"id": "one", "title": "One", "slots": []string{"b1"}}}})
			at = spec.AttachmentView{Template: "@pages", Version: 1, Data: view}
		}
		in := spec.IncomingCopy{ID: kernel.NewID("sc"), Audience: "public", Origin: spec.CopyOrigin{Source: "https://home.test", ArtifactID: "t_1", Version: 1},
			Content: spec.CopyContent{Title: "Week", Kind: spec.KindPost, Version: 1,
				Post: spec.PostView{ID: "p_1", Seq: 1, Title: "Week", Summary: word, Attachments: []spec.AttachmentView{at}}}}
		b, err := json.Marshal(in)
		w.must(t, err)
		return w.answerTo(t, "POST", "/api/v1/incoming/copies", key.Key, string(b))
	}
	for _, inView := range []bool{false, true} {
		if got := send(inView, func(*media.BlockUse) {}); !strings.HasPrefix(got, "20") {
			t.Fatalf("a good copy of a block (in a view: %v): %s", inView, got)
		}
		for name, change := range map[string]func(*media.BlockUse){
			"a picture never uploaded": func(b *media.BlockUse) {
				b.Pictures = []media.DrawingImage{{SHA256: sha("never uploaded"), Size: 5, Type: media.TypePNG, Name: "x.png"}}
			},
			"a file of somebody else as picture": func(b *media.BlockUse) {
				b.Pictures = []media.DrawingImage{{SHA256: secret, Size: int64(len("pixels of Private")), Type: media.TypePNG, Name: "plan.png"}}
			},
			"a page as a picture": func(b *media.BlockUse) {
				b.Pictures = []media.DrawingImage{put("page.html", media.TypeHTML, "<p>page</p>").DrawingImage()}
			},
			"eleven pictures": func(b *media.BlockUse) {
				for len(b.Pictures) < 11 {
					b.Pictures = append(b.Pictures, b.Pictures[0])
				}
			},
			"version 0":         func(b *media.BlockUse) { b.Version = 0 },
			"data that is text": func(b *media.BlockUse) { b.Data = json.RawMessage(`"x"`) },
			"data over 256 KB":  func(b *media.BlockUse) { b.Data = json.RawMessage(`{"title":"` + strings.Repeat("x", 300<<10) + `"}`) },
			"a name no block can have": func(b *media.BlockUse) {
				b.Name = `"><img src=x onerror=alert(1)> ` + strings.Repeat("long ", 2000)
			},
			"a built-in name": func(b *media.BlockUse) { b.Name = "webpage" },
		} {
			got := send(inView, change)
			if strings.HasPrefix(got, "20") {
				t.Errorf("in a view: %v: took a copy with %s: %.80s", inView, name, got)
			}
			var out spec.IncomingCopyOutput
			if i := strings.Index(got, "{"); i >= 0 && json.Unmarshal([]byte(got[i:]), &out) == nil && out.ID != "" {
				c, err := w.Store.Sharing().GetCopy(t.Context(), out.ID)
				w.must(t, err)
				if u, err := w.Sharing.CopyFile(t.Context(), c, secret); err == nil {
					t.Errorf("a copy with %s hands out the file of somebody else: %s", name, u.URL)
				}
			}
		}
	}
}
