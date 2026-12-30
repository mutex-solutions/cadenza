package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (w *together) reviewPut(t *testing.T, token, name, typ, body string) media.FileRef {
	t.Helper()
	f := media.FileRef{Name: name, Type: typ, Size: int64(len(body)), SHA256: sha(body)}
	w.upload(t, token, f, []byte(body))
	return f
}

// reviewScene is a whole save of a drawing that says word, uploaded as token's account.
func (w *together) reviewScene(t *testing.T, token, word string) spec.DrawingInput {
	t.Helper()
	return spec.DrawingInput{
		DrawingViews: spec.DrawingViews{
			PNG:     w.reviewPut(t, token, "map.png", media.TypePNG, "picture of "+word),
			SVG:     w.reviewPut(t, token, "map.svg", media.TypeOctetStream, "<svg><text>"+word+"</text></svg>"),
			SVGDark: w.reviewPut(t, token, "dark.svg", media.TypeOctetStream, "<svg><g><text>"+word+"</text></g></svg>"),
			Box:     []float64{0, 0, 20, 20},
		},
		File: w.reviewPut(t, token, "map.excalidraw", media.TypeOctetStream, `{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"`+word+`"}]}`),
	}
}

// reviewDrawing is Ana's own drawing with one version.
func (w *together) reviewDrawing(t *testing.T) (string, spec.DrawingInput) {
	t.Helper()
	in := w.reviewScene(t, w.anaToken, "first")
	var out spec.PublishOutput
	w.mustCall(t, "POST", "/api/v1/artifacts/drawings", w.anaToken, spec.DrawingNewInput{DrawingInput: in, Title: "Cities"}, &out)
	return out.ArtifactID, in
}

func (w *together) reviewVersions(t *testing.T, id string) int {
	t.Helper()
	posts, err := w.Store.Library().ListPosts(t.Context(), w.ana, id)
	w.must(t, err)
	return len(posts)
}

func (w *together) reviewSave(t *testing.T, id, token string, in spec.DrawingInput, base int) string {
	t.Helper()
	b, err := json.Marshal(spec.DrawingSaveInput{DrawingInput: in, BaseVersion: base})
	w.must(t, err)
	return w.answerTo(t, "POST", "/api/v1/artifacts/"+id+"/drawing", token, string(b))
}

// A person who may edit names, in each place a save has for a file, a file
// of the owner that was never given to them. No save may take it, and the
// drawing must not hand the file out afterwards.
func TestReviewDrawingSaveCannotNameAFileNeverGiven(t *testing.T) {
	w := newTogether(t)
	id, _ := w.reviewDrawing(t)
	w.place(t, w.ana, id, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	_, hash := w.sharedNote(t, w.anaToken, "Private")
	secret := media.FileRef{SHA256: hash, Size: int64(len("pixels of Private")), Type: media.TypePNG, Name: "plan.png"}
	plain := secret
	plain.Type = media.TypeOctetStream
	for name, change := range map[string]func(*spec.DrawingInput){
		"png":      func(in *spec.DrawingInput) { in.PNG = secret },
		"svg":      func(in *spec.DrawingInput) { in.SVG = plain; in.SVG.Name = "map.svg" },
		"svg_dark": func(in *spec.DrawingInput) { in.SVGDark = plain; in.SVGDark.Name = "dark.svg" },
		"file":     func(in *spec.DrawingInput) { in.File = plain; in.File.Name = "map.excalidraw" },
		"inside": func(in *spec.DrawingInput) {
			in.Inside = []media.FileRef{secret}
			in.File = w.reviewPut(t, w.maiToken, "map.excalidraw", media.TypeOctetStream,
				`{"type":"excalidraw","elements":[{"id":"i","type":"image","fileId":"p"}],"files":{"p":{"dataURL":"file:`+hash+`"}}}`)
		},
		"preview of inside": func(in *spec.DrawingInput) {
			own := w.reviewPut(t, w.maiToken, "own.png", media.TypePNG, "mai's own picture")
			own.PreviewSHA256 = hash
			in.Inside = []media.FileRef{own}
			in.File = w.reviewPut(t, w.maiToken, "map.excalidraw", media.TypeOctetStream,
				`{"type":"excalidraw","elements":[{"id":"i","type":"image","fileId":"p"}],"files":{"p":{"dataURL":"file:`+own.SHA256+`"}}}`)
		},
		"preview of png": func(in *spec.DrawingInput) { in.PNG.PreviewSHA256 = hash },
	} {
		in := w.reviewScene(t, w.maiToken, "by Mai "+name)
		change(&in)
		if got := w.reviewSave(t, id, w.maiToken, in, 1); strings.HasPrefix(got, "20") {
			t.Errorf("a save that names the owner's file as %s: %s", name, got)
		}
		if got := w.answerTo(t, "GET", "/api/v1/artifacts/"+id+"/files/"+hash, w.maiToken, ""); !strings.HasPrefix(got, "404") {
			t.Errorf("after naming it as %s, the drawing hands out the owner's file: %s", name, got)
		}
	}
	if n := w.reviewVersions(t, id); n != 1 {
		t.Errorf("%d versions; want 1", n)
	}
	// The same for the pictures added later to a version that has none.
	agentMade := w.agentDrawing(t)
	w.place(t, w.ana, agentMade, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	in := w.reviewScene(t, w.maiToken, "pictures by Mai")
	in.PNG = secret
	b, err := json.Marshal(spec.DrawingPicturesInput{DrawingViews: in.DrawingViews, Version: 1})
	w.must(t, err)
	if got := w.answerTo(t, "POST", "/api/v1/artifacts/"+agentMade+"/drawing/pictures", w.maiToken, string(b)); strings.HasPrefix(got, "20") {
		t.Errorf("pictures that name the owner's file: %s", got)
	}
	if got := w.answerTo(t, "GET", "/api/v1/artifacts/"+agentMade+"/files/"+hash, w.maiToken, ""); !strings.HasPrefix(got, "404") {
		t.Errorf("the drawing hands out the owner's file: %s", got)
	}
}

// draw is for the owner's agent that may edit this drawing, and nobody else.
func TestReviewDrawIsForTheAgentThatMayEdit(t *testing.T) {
	w := newTogether(t)
	change := `{"base_version":1,"set":[{"id":"a","text":"changed"}]}`
	own, _ := w.reviewDrawing(t)
	if got := w.answerTo(t, "POST", "/api/v1/artifacts/"+own+"/draw", w.agentKey, change); refusedForWho(t, got) {
		t.Errorf("an agent changed the owner's drawing without being let: %s", got)
	}
	agentMade := w.agentDrawing(t)
	otherKey, _ := w.Session(t, w.machine, "s-2")
	if got := w.answerTo(t, "POST", "/api/v1/artifacts/"+agentMade+"/draw", otherKey, change); refusedForWho(t, got) {
		t.Errorf("another session changed an agent's drawing while agents edit only their own: %s", got)
	}
	w.place(t, w.ana, agentMade, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	w.place(t, w.ana, own, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	maisAgent := w.invitedAgent(t)
	var key spec.HostKeyOutput
	w.mustCall(t, "POST", "/api/v1/host-keys", w.anaToken, spec.HostKeyInput{Label: "Other server"}, &key)
	for who, token := range map[string]string{"the agent of a person who may edit": maisAgent, "another server": key.Key, "a made-up key": "cdz_nobody"} {
		for _, id := range []string{own, agentMade} {
			if got := w.answerTo(t, "POST", "/api/v1/artifacts/"+id+"/draw", token, change); refusedForWho(t, got) {
				t.Errorf("draw by %s: %s", who, got)
			}
			body, err := json.Marshal(spec.DrawingSaveInput{DrawingInput: w.reviewScene(t, w.anaToken, "x"), BaseVersion: 1})
			w.must(t, err)
			for _, path := range []string{"/drawing", "/drawing/pictures"} {
				if got := w.answerTo(t, "POST", "/api/v1/artifacts/"+id+path, token, string(body)); refusedForWho(t, got) {
					t.Errorf("%s by %s: %s", path, who, got)
				}
			}
		}
		if got := w.answerTo(t, "POST", "/api/v1/artifacts/drawings", token, "{}"); refusedForWho(t, got) {
			t.Errorf("drawing-new by %s: %s", who, got)
		}
	}
	if a, b := w.reviewVersions(t, own), w.reviewVersions(t, agentMade); a != 1 || b != 1 {
		t.Errorf("versions %d and %d; want 1 and 1", a, b)
	}
	// The agent that made it may.
	if got := w.answerTo(t, "POST", "/api/v1/artifacts/"+agentMade+"/draw", w.agentKey, change); !strings.HasPrefix(got, "200") {
		t.Errorf("the agent that made the drawing: %s", got)
	}
}

// refusedForWho reports an answer that let the caller in, and shows what a
// refused one says. A refusal is about who asks, never about what was sent.
func refusedForWho(t *testing.T, got string) bool {
	t.Helper()
	t.Logf("%.110s", got)
	return !strings.HasPrefix(got, "401") && !strings.HasPrefix(got, "403") && !strings.HasPrefix(got, "404")
}

// Two people save from the same version at the same moment: one becomes the
// next version, the other is told, and nothing is merged or lost.
func TestReviewTwoDrawingSavesAtOnce(t *testing.T) {
	w := newTogether(t)
	id, _ := w.reviewDrawing(t)
	w.place(t, w.ana, id, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	for round := 1; round <= 5; round++ {
		bodies := map[string]spec.DrawingInput{
			w.anaToken: w.reviewScene(t, w.anaToken, fmt.Sprintf("Ana %d", round)),
			w.maiToken: w.reviewScene(t, w.maiToken, fmt.Sprintf("Mai %d", round)),
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		start := make(chan struct{})
		got := map[string]string{}
		for token, in := range bodies {
			b, err := json.Marshal(spec.DrawingSaveInput{DrawingInput: in, BaseVersion: round})
			w.must(t, err)
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				s := w.answerTo(t, "POST", "/api/v1/artifacts/"+id+"/drawing", token, string(b))
				mu.Lock()
				got[token] = s
				mu.Unlock()
			}()
		}
		close(start)
		wg.Wait()
		saved, stale := 0, 0
		for _, s := range got {
			switch {
			case strings.HasPrefix(s, "200") && strings.Contains(s, fmt.Sprintf(`"version":%d`, round+1)):
				saved++
			case strings.HasPrefix(s, "409") && strings.Contains(s, `"stale"`):
				stale++
			}
		}
		if saved != 1 || stale != 1 {
			t.Fatalf("round %d: %d saved and %d told it is stale: %v", round, saved, stale, got)
		}
		if n := w.reviewVersions(t, id); n != round+1 {
			t.Fatalf("round %d: %d versions", round, n)
		}
	}
}

// The same save sent again (the answer was lost) makes no second version.
// The same drawing saved from an old version by somebody else is not told
// it was saved either: it has to hear that another version came.
func TestReviewRepeatedDrawingSave(t *testing.T) {
	w := newTogether(t)
	id, first := w.reviewDrawing(t)
	w.place(t, w.ana, id, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	in := w.reviewScene(t, w.maiToken, "second")
	for i := 0; i < 3; i++ {
		if got := w.reviewSave(t, id, w.maiToken, in, 1); !strings.HasPrefix(got, "200") || !strings.Contains(got, `"version":2`) {
			t.Errorf("save %d: %s", i+1, got)
		}
	}
	if n := w.reviewVersions(t, id); n != 2 {
		t.Errorf("%d versions after one save sent three times; want 2", n)
	}
	// Ana goes back to the first drawing: a real change, so a version of its own.
	if got := w.reviewSave(t, id, w.anaToken, first, 2); !strings.HasPrefix(got, "200") || !strings.Contains(got, `"version":3`) {
		t.Errorf("saving the first drawing again as version 3: %s", got)
	}
	// Mai still has version 2 open and saves a third drawing from it.
	third := w.reviewScene(t, w.maiToken, "third")
	if got := w.reviewSave(t, id, w.maiToken, third, 2); !strings.HasPrefix(got, "409") {
		t.Errorf("a save from version 2 after version 3 came: %s", got)
	}
}

// Mai uploads a save's files, then loses the right before the save arrives.
// It is refused like for a stranger and nothing of it stays with the owner.
func TestReviewDrawingSaveAfterTheRightWasTaken(t *testing.T) {
	for _, state := range []struct{ role, state string }{{librarydomain.RoleView, librarydomain.ShareIn}, {librarydomain.RoleEdit, librarydomain.ShareRemoved}} {
		w := newTogether(t)
		id, _ := w.reviewDrawing(t)
		w.place(t, w.ana, id, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
		in := w.reviewScene(t, w.maiToken, "too late")
		w.place(t, w.ana, id, w.mai, state.role, state.state)
		if got := w.reviewSave(t, id, w.maiToken, in, 1); !strings.HasPrefix(got, "404") {
			t.Errorf("%s %s: %s", state.role, state.state, got)
		}
		for _, f := range []media.FileRef{in.File, in.PNG, in.SVG, in.SVGDark} {
			if _, err := w.Store.Files().GetFile(t.Context(), w.ana, f.SHA256); !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("%s %s: the owner now has %s: %v", state.role, state.state, f.Name, err)
			}
		}
		if n := w.reviewVersions(t, id); n != 1 {
			t.Errorf("%d versions", n)
		}
	}
}

// A save whose uploads never finished: the links were asked for, some bytes
// never arrived. Nothing is stored, and the same save works once they are there.
func TestReviewHalfFinishedDrawingSave(t *testing.T) {
	w := newTogether(t)
	id, _ := w.reviewDrawing(t)
	w.place(t, w.ana, id, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	for _, token := range []string{w.anaToken, w.maiToken} {
		owner, who := w.ana, "Ana"
		if token == w.maiToken {
			owner, who = w.mai, "Mai"
		}
		base := w.reviewVersions(t, id)
		in := w.reviewScene(t, token, "half of "+who)
		dark := "<svg><g><text>never arrived " + who + "</text></g></svg>"
		in.SVGDark = media.FileRef{Name: "dark.svg", Type: media.TypeOctetStream, Size: int64(len(dark)), SHA256: sha(dark)}
		w.mustCall(t, "POST", "/api/v1/uploads", token, spec.UploadRequest{Files: []media.FileRef{in.SVGDark}}, nil)
		if got := w.reviewSave(t, id, token, in, base); strings.HasPrefix(got, "20") {
			t.Errorf("saved without one of its pictures: %s", got)
		}
		for _, f := range []media.FileRef{in.File, in.PNG, in.SVG} {
			if _, err := w.Store.Files().GetFile(t.Context(), w.ana, f.SHA256); !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("the refused save left %s with the owner: %v", f.Name, err)
			}
			if _, err := w.Store.Files().GetFile(t.Context(), owner, f.SHA256); !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("the refused save left %s with its sender: %v", f.Name, err)
			}
		}
		if n := w.reviewVersions(t, id); n != base {
			t.Errorf("%d versions; want %d", n, base)
		}
		w.Blobs.Put(in.SVGDark.SHA256, []byte(dark))
		if got := w.reviewSave(t, id, token, in, base); !strings.HasPrefix(got, "200") {
			t.Errorf("the same save with all its files: %s", got)
		}
	}
}

// What each file of a drawing is recorded as decides what it is served as:
// the vector pictures and the scene are plain bytes, which storage sends as a
// download, never as a picture or page of its own.
func TestReviewDrawingFilesAreRecordedAsPlainBytes(t *testing.T) {
	w := newTogether(t)
	id, in := w.reviewDrawing(t)
	w.place(t, w.ana, id, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	second := w.reviewScene(t, w.maiToken, "second")
	if got := w.reviewSave(t, id, w.maiToken, second, 1); !strings.HasPrefix(got, "200") {
		t.Fatal(got)
	}
	for _, d := range []spec.DrawingInput{in, second} {
		for _, f := range []media.FileRef{d.SVG, d.SVGDark, d.File, d.PNG} {
			rec, err := w.Store.Files().GetFile(t.Context(), w.ana, f.SHA256)
			w.must(t, err)
			want := media.TypeOctetStream
			if f.SHA256 == d.PNG.SHA256 {
				want = media.TypePNG
			}
			if rec.Type != want {
				t.Errorf("%s is recorded as %s; want %s", f.Name, rec.Type, want)
			}
		}
	}
	// Pictures a person who may edit adds to an agent's version, and a photo
	// they put inside a drawing, are the owner's from then on: in backups, in
	// exports, and when that person leaves.
	agentMade := w.agentDrawing(t)
	w.place(t, w.ana, agentMade, w.mai, librarydomain.RoleEdit, librarydomain.ShareIn)
	late := w.reviewScene(t, w.maiToken, "pictures later")
	b, err := json.Marshal(spec.DrawingPicturesInput{DrawingViews: late.DrawingViews, Version: 1})
	w.must(t, err)
	if got := w.answerTo(t, "POST", "/api/v1/artifacts/"+agentMade+"/drawing/pictures", w.maiToken, string(b)); !strings.HasPrefix(got, "20") {
		t.Fatal(got)
	}
	photo := w.reviewPut(t, w.maiToken, "photo.png", media.TypePNG, "mai's photo")
	third := w.reviewScene(t, w.maiToken, "third")
	third.Inside = []media.FileRef{photo}
	third.File = w.reviewPut(t, w.maiToken, "map.excalidraw", media.TypeOctetStream, `{"type":"excalidraw","elements":[{"id":"i","type":"image","fileId":"p"}],"files":{"p":{"dataURL":"file:`+photo.SHA256+`"}}}`)
	if got := w.reviewSave(t, id, w.maiToken, third, 2); !strings.HasPrefix(got, "200") {
		t.Fatal(got)
	}
	for page, refs := range map[string][]media.FileRef{agentMade: {late.PNG, late.SVG, late.SVGDark}, id: {photo, third.File}} {
		for _, f := range refs {
			if rec, err := w.Store.Files().GetFile(t.Context(), w.ana, f.SHA256); err != nil || rec.Type != f.Type {
				t.Errorf("%s from a person who may edit is not the owner's: %+v %v", f.Name, rec, err)
			}
			for who, token := range map[string]string{"the owner": w.anaToken, "who may edit": w.maiToken} {
				if got := w.answerTo(t, "GET", "/api/v1/artifacts/"+page+"/files/"+f.SHA256, token, ""); !strings.HasPrefix(got, "200") {
					t.Errorf("%s reads %s: %s", who, f.Name, got)
				}
			}
		}
	}
	w.checkDrawingTypesRefused(t, id)
}

func (w *together) checkDrawingTypesRefused(t *testing.T, id string) {
	t.Helper()
	// No type a caller can give makes a vector picture anything else.
	for _, typ := range []string{"image/svg+xml", media.TypeHTML, media.TypePNG, "text/xml", "application/xhtml+xml"} {
		bad := w.reviewScene(t, w.anaToken, "typed "+typ)
		bad.SVG.Type = typ
		if got := w.reviewSave(t, id, w.anaToken, bad, 3); strings.HasPrefix(got, "20") {
			t.Errorf("a vector picture sent as %s: %s", typ, got)
		}
		bad = w.reviewScene(t, w.anaToken, "typed scene "+typ)
		bad.File.Type = typ
		if got := w.reviewSave(t, id, w.anaToken, bad, 3); strings.HasPrefix(got, "20") {
			t.Errorf("a scene sent as %s: %s", typ, got)
		}
	}
	for _, typ := range []string{"image/svg+xml", media.TypeHTML, media.TypePDF, media.TypeOctetStream, media.TypeMP4} {
		bad := w.reviewScene(t, w.anaToken, "png typed "+typ)
		bad.PNG.Type = typ
		if got := w.reviewSave(t, id, w.anaToken, bad, 3); strings.HasPrefix(got, "20") {
			t.Errorf("the picture sent as %s: %s", typ, got)
		}
	}
}

// Another server sends a copy of a drawing. What it says about the drawing's
// pictures is checked like a save here: a picture that would run code or load
// from outside, a scene the editor must not open, and a hash it never
// uploaded are all refused, and no copy is kept.
func TestReviewIncomingCopyOfADrawingIsChecked(t *testing.T) {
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
	send := func(change func(scene *media.FileRef, d *media.DrawingPictures)) string {
		n++
		word := fmt.Sprint("copy ", n)
		png := put("map.png", media.TypePNG, "png of "+word)
		scene := put("map.excalidraw", media.TypeOctetStream, `{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"`+word+`"}]}`)
		scene.Drawing = &media.DrawingPictures{PNG: png.SHA256, Shapes: 1, Box: []float64{0, 0, 10, 10},
			SVG: put("drawing.svg", media.TypeOctetStream, "<svg><text>"+word+"</text></svg>").SHA256, SVGDark: put("drawing.svg", media.TypeOctetStream, "<svg><g><text>"+word+"</text></g></svg>").SHA256}
		change(&scene, scene.Drawing)
		in := spec.IncomingCopy{ID: kernel.NewID("sc"), Audience: "public", Origin: spec.CopyOrigin{Source: "https://home.test", ArtifactID: "t_1", Version: 1},
			Content: spec.CopyContent{Title: "Map", Kind: spec.KindDrawing, Version: 1,
				Post: spec.PostView{ID: "p_1", Seq: 1, Title: "Map", Summary: word, Attachments: []spec.AttachmentView{{File: &png}, {File: &scene}}}}}
		b, err := json.Marshal(in)
		w.must(t, err)
		return w.answerTo(t, "POST", "/api/v1/incoming/copies", key.Key, string(b))
	}
	if got := send(func(*media.FileRef, *media.DrawingPictures) {}); !strings.HasPrefix(got, "20") {
		t.Fatalf("a good copy of a drawing: %s", got)
	}
	for name, change := range map[string]func(*media.FileRef, *media.DrawingPictures){
		"a script in the picture": func(_ *media.FileRef, d *media.DrawingPictures) {
			d.SVG = put("drawing.svg", media.TypeOctetStream, "<svg><script>alert(1)</script></svg>").SHA256
		},
		"an outside font in the dark picture": func(_ *media.FileRef, d *media.DrawingPictures) {
			d.SVGDark = put("drawing.svg", media.TypeOctetStream, "<svg><style>@font-face{src:url(https://esm.sh/x.woff2)}</style></svg>").SHA256
		},
		"an embed in the scene": func(f *media.FileRef, _ *media.DrawingPictures) {
			d := f.Drawing
			*f = put("map.excalidraw", media.TypeOctetStream, `{"type":"excalidraw","elements":[{"id":"a","type":"iframe","link":"https://example.com"}]}`)
			f.Drawing = d
		},
		"a picture never uploaded":       func(_ *media.FileRef, d *media.DrawingPictures) { d.SVG = sha("never uploaded") },
		"a file of somebody else as svg": func(_ *media.FileRef, d *media.DrawingPictures) { d.SVGDark = secret },
		"a file of somebody else inside": func(_ *media.FileRef, d *media.DrawingPictures) {
			d.Inside = []media.DrawingImage{{SHA256: secret, Size: int64(len("pixels of Private")), Type: media.TypePNG, Name: "plan.png"}}
		},
		"a page inside": func(_ *media.FileRef, d *media.DrawingPictures) {
			d.Inside = []media.DrawingImage{put("page.html", media.TypeHTML, "<p>page</p>").DrawingImage()}
		},
	} {
		if got := send(change); strings.HasPrefix(got, "20") {
			t.Errorf("took a copy with %s: %.160s", name, got)
		}
	}
	// What it says beside that is stored as it came. None of it opens a file,
	// but the apps read it, so it should be what a save here would have made.
	for name, change := range map[string]func(*media.FileRef, *media.DrawingPictures){
		"a png that is not the picture attached": func(_ *media.FileRef, d *media.DrawingPictures) { d.PNG = secret },
		"a png that is no hash":                  func(_ *media.FileRef, d *media.DrawingPictures) { d.PNG = "../../etc/passwd" },
		"a box of a thousand numbers":            func(_ *media.FileRef, d *media.DrawingPictures) { d.Box = make([]float64, 1000) },
		"a negative count of shapes":             func(_ *media.FileRef, d *media.DrawingPictures) { d.Shapes = -5 },
	} {
		got := send(change)
		if strings.HasPrefix(got, "20") {
			t.Errorf("took a copy with %s: %.60s", name, got)
		}
		var out spec.IncomingCopyOutput
		if json.Unmarshal([]byte(got[strings.Index(got, "{"):]), &out) == nil && out.ID != "" {
			c, err := w.Store.Sharing().GetCopy(t.Context(), out.ID)
			w.must(t, err)
			if u, err := w.Sharing.CopyFile(t.Context(), c, secret); err == nil {
				t.Errorf("a copy with %s hands out the file of somebody else: %s", name, u.URL)
			}
		}
	}
}

// readsSlowly is file storage where reading one file takes as long as the test says.
type readsSlowly struct {
	library.Files
	hash             string
	reading, release chan struct{}
}

func (f readsSlowly) ReadConfirmed(ctx context.Context, ref media.FileRef, limit int64) ([]byte, error) {
	if ref.SHA256 == f.hash {
		close(f.reading)
		<-f.release
	}
	return f.Files.ReadConfirmed(ctx, ref, limit)
}

// A save reads up to 8 MB from file storage and checks it (18 s for one
// crafted picture, see the drawing package). While it does, somebody else on
// the server, in an account and artifact of their own, must be able to write.
func TestReviewDrawingSaveDoesNotHoldUpOtherWrites(t *testing.T) {
	// Both accounts fell on stripe 1 of the old 64-way FNV-1a quota lock.
	w := &together{harness: newHarness(t), ana: "a_000000000000000000000008", mai: "a_000000000000000000000044"}
	w.Public(t)
	testkit.AddAccounts(t, w.Store, w.ana, w.mai)
	var err error
	w.anaToken, err = w.SignIn(w.ana)
	w.must(t, err)
	w.maiToken, err = w.SignIn(w.mai)
	w.must(t, err)
	id, _ := w.reviewDrawing(t)
	in := w.reviewScene(t, w.anaToken, "second")
	slow := readsSlowly{Files: w.Files, hash: in.SVGDark.SHA256, reading: make(chan struct{}), release: make(chan struct{})}
	x, err := w.Library.Resolve(t.Context(), library.Caller{Account: w.ana}, id, librarydomain.RoleEdit)
	w.must(t, err)
	other := w.reviewPut(t, w.maiToken, "own.png", media.TypePNG, "mai's own picture")
	d := specmap.DrawingFromSpec(in)
	d.BaseVersion = 1
	saved, uploaded := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := w.overWithFiles(w.Store.Library(), slow).SaveDrawing(context.Background(), x, d)
		saved <- err
	}()
	select {
	case <-slow.reading:
	case err := <-saved:
		t.Fatalf("save ended before reading the picture: %v", err)
	}
	go func() {
		_, err := w.Library.Upload(context.Background(), w.mai, library.UploadArtifactInput{Title: "Mai's own", Files: []media.FileRef{other}})
		uploaded <- err
	}()
	select {
	case err = <-uploaded:
		close(slow.release)
	case <-time.After(30 * time.Second): // held up, it waits for good: a busy machine only takes long
		t.Error("while a drawing's pictures are read and checked, another person's upload to their own account waits")
		close(slow.release)
		err = <-uploaded
	}
	if err != nil {
		t.Errorf("the upload: %v", err)
	}
	if err = <-saved; err != nil {
		t.Errorf("the save: %v", err)
	}
}

// Two changes by the agent from the same version: one becomes the next
// version, the other hears that the drawing changed.
func TestReviewTwoDrawsAtOnce(t *testing.T) {
	w := newTogether(t)
	id := w.agentDrawing(t)
	for round := 1; round <= 5; round++ {
		var wg sync.WaitGroup
		start := make(chan struct{})
		got := make([]string, 2)
		for i := range got {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				got[i] = w.answerTo(t, "POST", "/api/v1/artifacts/"+id+"/draw", w.agentKey, fmt.Sprintf(`{"base_version":%d,"set":[{"id":"a","text":"round %d by %d"}]}`, round, round, i))
			}()
		}
		close(start)
		wg.Wait()
		saved, stale := 0, 0
		for _, s := range got {
			switch {
			case strings.HasPrefix(s, "200") && strings.Contains(s, fmt.Sprintf(`"version":%d`, round+1)):
				saved++
			case strings.HasPrefix(s, "409"):
				stale++
			}
		}
		if saved != 1 || stale != 1 || w.reviewVersions(t, id) != round+1 {
			t.Fatalf("round %d: %d saved, %d refused, %d versions: %v", round, saved, stale, w.reviewVersions(t, id), got)
		}
	}
}
