package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func testDrawingPictures(t *testing.T, s Store) {
	r := s.Library()
	m, a := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, MachineID: m, SessionID: a}, "Plan", t0)
	th.Kind = "drawing"
	must(t, r.CreateThread(ctx, th))
	f := media.FileRef{Name: "plan.excalidraw", SHA256: sha('a')}
	p := &library.Post{ID: "p_map", Owner: owner, ThreadID: th.ID, Seq: 1, Title: "Plan", SessionID: a, RetryID: "map", CreatedAt: t0, Attachments: []library.Attachment{{File: &f}}, Files: []string{f.SHA256}}
	must(t, r.CreatePost(ctx, p))
	f.Drawing = &media.DrawingPictures{SVG: sha('b'), PNG: sha('c')}
	p.Attachments = []library.Attachment{{File: &media.FileRef{SHA256: sha('c')}}, {Index: 1, File: &f}}
	p.Files = []string{sha('b'), sha('c')}
	must(t, r.AddDrawingPictures(ctx, p))
	posts, err := r.ListPosts(ctx, owner, th.ID)
	must(t, err)
	if len(posts) != 1 || len(posts[0].Attachments) != 2 || posts[0].Attachments[1].File.Drawing.SVG != sha('b') {
		t.Fatal("pictures did not join the same version")
	}
	ts, err := r.FileThreads(ctx, pv1, sha('b'), "", 100)
	must(t, err)
	if len(ts) != 1 {
		t.Fatal("missing SVG index")
	}
}

// A drawing opened from a file is an upload that keeps what is known of its
// scene until the picture comes, and the photos inside after it.
func testOpenedDrawingPictures(t *testing.T, s Store) {
	r := s.Library()
	th, err := library.NewOwnerArtifact(owner, librarydomain.KindUpload, "Plan", t0)
	must(t, err)
	must(t, r.CreateThread(ctx, th))
	f := media.FileRef{Name: "plan.excalidraw", SHA256: sha('a'),
		Drawing: &media.DrawingPictures{Shapes: 2, Inside: []media.DrawingImage{{SHA256: sha('d'), Type: media.TypePNG, Name: "photo.png", Size: 5}}}}
	p := &library.Post{ID: "p_opened", Owner: owner, ThreadID: th.ID, Seq: 1, Title: "Plan", RetryID: "opened", CreatedAt: t0,
		Attachments: []library.Attachment{{File: &f}}, Files: f.Hashes()}
	must(t, r.CreatePost(ctx, p))
	read := func(attachments int) *media.DrawingPictures {
		t.Helper()
		posts, err := r.ListPosts(ctx, owner, th.ID)
		must(t, err)
		if len(posts) != 1 || len(posts[0].Attachments) != attachments {
			t.Fatalf("%d versions, want 1 with %d attachments", len(posts), attachments)
		}
		d := posts[0].Attachments[attachments-1].File.Drawing
		if d == nil || d.Shapes != 2 || len(d.Inside) != 1 || d.Inside[0].SHA256 != sha('d') {
			t.Fatalf("the scene came back with %+v", d)
		}
		return d
	}
	read(1)
	with := f
	with.Drawing = &media.DrawingPictures{SVG: sha('b'), PNG: sha('c'), Shapes: 2, Inside: f.Drawing.Inside}
	p.Attachments = []library.Attachment{{File: &media.FileRef{SHA256: sha('c')}}, {Index: 1, File: &with}}
	p.Files = []string{sha('b'), sha('c')}
	must(t, r.AddDrawingPictures(ctx, p))
	if d := read(2); d.SVG != sha('b') {
		t.Fatalf("the picture did not join the version: %+v", d)
	}
	for _, h := range []string{sha('b'), sha('c'), sha('d')} {
		ts, err := r.FileThreads(ctx, pv1, h, "", 100)
		must(t, err)
		if len(ts) != 1 {
			t.Errorf("%s is in %d artifacts, want 1", h[:4], len(ts))
		}
	}
}
