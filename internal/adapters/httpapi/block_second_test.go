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

// A copy from a server of this version keeps its block: the largest record
// such a server writes (ten pictures, data just under 256 KB) is taken as a
// file and inside a page, and stored as sent. Records no server writes are
// refused, with other inputs than the first review's.
func TestSecondIncomingCopyOfABlock(t *testing.T) {
	w := newTogether(t)
	var key spec.HostKeyOutput
	w.mustCall(t, "POST", "/api/v1/host-keys", w.maiToken, spec.HostKeyInput{Label: "Other server"}, &key)
	n := 0
	put := func(name, typ, body string) media.FileRef {
		f := media.FileRef{Name: name, Type: typ, Size: int64(len(body)), SHA256: sha(body)}
		w.mustCall(t, "POST", "/api/v1/incoming/uploads", key.Key, spec.UploadRequest{Files: []media.FileRef{f}}, nil)
		w.Blobs.Put(f.SHA256, []byte(body))
		return f
	}
	type shape struct {
		name string
		wrap func(page media.FileRef) spec.AttachmentView
	}
	view := func(block string, value func(media.FileRef) any) func(media.FileRef) spec.AttachmentView {
		return func(page media.FileRef) spec.AttachmentView {
			v, _ := json.Marshal(map[string]any{"template": "@pages", "version": 1, "slots": []any{map[string]any{"name": "b1", "block": block, "label": "", "value": value(page)}},
				"pages": []any{map[string]any{"id": "one", "title": "One", "slots": []string{"b1"}}}})
			return spec.AttachmentView{Template: "@pages", Version: 1, Data: v}
		}
	}
	shapes := []shape{
		{"a file", func(page media.FileRef) spec.AttachmentView { return spec.AttachmentView{File: &page} }},
		{"a web page of a page", view("webpage", func(f media.FileRef) any { return map[string]any{"file": f} })},
		{"a file block of a page", view("file", func(f media.FileRef) any { return map[string]any{"file": f} })},
		{"a slot of the block's own name", view("weekly-numbers", func(f media.FileRef) any { return map[string]any{"file": f} })},
	}
	send := func(s shape, change func(f *media.FileRef)) (string, string) {
		n++
		word := fmt.Sprint("copy ", n)
		page := put("weekly-numbers-1.block.html", media.TypeHTML, "<b>"+word+"</b>")
		page.Block = &media.BlockUse{Name: "weekly-numbers", Version: 1, Data: json.RawMessage(`{"title":"` + word + `"}`),
			Pictures: []media.DrawingImage{put("shot.png", media.TypePNG, "png of "+word).DrawingImage()}}
		change(&page)
		in := spec.IncomingCopy{ID: kernel.NewID("sc"), Audience: "public", Origin: spec.CopyOrigin{Source: "https://home.test", ArtifactID: "t_1", Version: 1},
			Content: spec.CopyContent{Title: "Week", Kind: spec.KindPost, Version: 1,
				Post: spec.PostView{ID: "p_1", Seq: 1, Title: "Week", Summary: word, Attachments: []spec.AttachmentView{s.wrap(page)}}}}
		b, err := json.Marshal(in)
		w.must(t, err)
		return w.answerTo(t, "POST", "/api/v1/incoming/copies", key.Key, string(b)), word
	}
	for _, s := range shapes {
		// The largest true record.
		got, word := send(s, func(f *media.FileRef) {
			for i := 1; i < 10; i++ {
				f.Block.Pictures = append(f.Block.Pictures, put(fmt.Sprintf("shot-%d.png", i), media.TypePNG, fmt.Sprint("png ", n, i)).DrawingImage())
			}
			f.Block.Data = json.RawMessage(`{"title":"` + fmt.Sprint("copy ", n) + `","note":"` + strings.Repeat("x", 250<<10) + `"}`)
		})
		if !strings.HasPrefix(got, "20") {
			t.Errorf("%s: the largest true copy of a block is refused: %.200s", s.name, got)
			continue
		}
		var out spec.IncomingCopyOutput
		_ = json.Unmarshal([]byte(got[strings.Index(got, "{"):]), &out)
		c, err := w.Store.Sharing().GetCopy(t.Context(), out.ID)
		w.must(t, err)
		stored, _ := json.Marshal(c.Content)
		if !strings.Contains(string(stored), `"block":{"name":"weekly-numbers","version":1,"data":{"title":"`+word+`"`) || strings.Count(string(stored), `shot`) < 10 {
			t.Errorf("%s: the stored copy lost its block record: %.300s", s.name, stored)
		}
		for name, change := range recordsNoServerWrites(put) {
			got, _ := send(s, change)
			t.Logf("%s, %s: %.60s", s.name, name, got)
			if strings.HasPrefix(got, "20") {
				t.Errorf("%s: took a copy with %s: %.80s", s.name, name, got)
			}
		}
	}
}

// recordsNoServerWrites are changes to a true block record that make it one
// no server of this version sends.
func recordsNoServerWrites(put func(name, typ, body string) media.FileRef) map[string]func(f *media.FileRef) {
	count := 0
	n := func() int { count++; return count }
	return map[string]func(f *media.FileRef){
		"version -1":                func(f *media.FileRef) { f.Block.Version = -1 },
		"data that is a list":       func(f *media.FileRef) { f.Block.Data = json.RawMessage(`[{"title":"x"}]`) },
		"data that is null":         func(f *media.FileRef) { f.Block.Data = json.RawMessage(`null`) },
		"no data":                   func(f *media.FileRef) { f.Block.Data = nil },
		"a name with capitals":      func(f *media.FileRef) { f.Block.Name = "Weekly Numbers" },
		"the name block":            func(f *media.FileRef) { f.Block.Name = "block" },
		"a name of 41 letters":      func(f *media.FileRef) { f.Block.Name = strings.Repeat("a", 41) },
		"a name with a line break":  func(f *media.FileRef) { f.Block.Name = "weekly\nnumbers" },
		"a picture with a folder":   func(f *media.FileRef) { f.Block.Pictures[0].Name = "../../shot.png" },
		"a picture of no bytes":     func(f *media.FileRef) { f.Block.Pictures[0].Size = 0 },
		"a picture with a bad hash": func(f *media.FileRef) { f.Block.Pictures[0].SHA256 = "zz" },
		"a PDF as a picture": func(f *media.FileRef) {
			f.Block.Pictures[0] = put("a.pdf", media.TypePDF, "%PDF "+fmt.Sprint(n())).DrawingImage()
		},
		"a record on a picture": func(f *media.FileRef) {
			b := f.Block
			*f = put("p.png", media.TypePNG, "png "+fmt.Sprint(n()))
			f.Block = b
		},
		"a record on a file never sent": func(f *media.FileRef) { f.SHA256 = sha("never sent " + fmt.Sprint(n())) },
	}
}
