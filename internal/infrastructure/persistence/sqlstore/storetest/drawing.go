package storetest

import (
	"testing"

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
	ts, err := r.FileThreads(ctx, owner, sha('b'), "", 100)
	must(t, err)
	if len(ts) != 1 {
		t.Fatal("missing SVG index")
	}
}
