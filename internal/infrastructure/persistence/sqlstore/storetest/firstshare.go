package storetest

import (
	"fmt"
	"math"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What a first share reads: posts one at a time from the newest, the number of
// a version without posts that only ask, and replies without their text; of
// this artifact and this owner only.
func testFirstShareReads(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newAgentWork(t, s, "Plan", false)
	r := s.Library()
	must(t, r.CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: w.thread, Seq: 2, Title: "Ship it?",
		SessionID: w.a.SessionID, RetryID: "r2", CreatedAt: t0, Question: true}))
	must(t, r.CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: w.thread, Seq: 4, Title: "Plan, again",
		SessionID: w.a.SessionID, RetryID: "r4", CreatedAt: t0, Attachments: []library.Attachment{{Index: 0, Template: "note", Version: 1,
			Data: []byte(`{"text":"x"}`), View: []byte(`{}`)}}}))
	other := library.NewThread(w.a, "Other", t0)
	must(t, r.CreateThread(ctx, other))
	must(t, r.CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: other.ID, Seq: 3, Title: "Other",
		SessionID: w.a.SessionID, RetryID: "r3", CreatedAt: t0}))

	var got []string
	for before := math.MaxInt32; ; {
		p, err := r.PostBefore(ctx, owner, w.thread, before)
		if kernel.Is(err, kernel.KindNotFound) {
			break
		}
		must(t, err)
		before = p.Seq
		got = append(got, fmt.Sprint(p.Seq, " ", p.Title, " ", p.Question, " ", len(p.Attachments)))
	}
	if want := "[4 Plan, again false 1 2 Ship it? true 0 1 Plan false 0]"; fmt.Sprint(got) != want {
		t.Errorf("posts from the newest: %v, want %s", got, want)
	}
	for seq, want := range map[int]int{0: 0, 1: 1, 2: 1, 3: 1, 4: 2, math.MaxInt32: 2} {
		n, err := r.CountVersions(ctx, owner, w.thread, seq)
		must(t, err)
		if n != want {
			t.Errorf("versions up to %d: %d, want %d", seq, n, want)
		}
	}
	file := media.FileRef{SHA256: fmt.Sprintf("%064d", 7), Size: 1, Type: media.TypePNG, Name: "a.png"}
	for i, kind := range []string{librarydomain.ReplyComment, librarydomain.ReplyAnswer} {
		must(t, r.CreateReply(ctx, &library.Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: w.thread, PostID: w.post, Kind: kind,
			Text: "x", Files: []media.FileRef{file}[:1-i], Seq: int64(90 + i), CreatedAt: t0}))
	}
	replies, err := r.ReplyBriefs(ctx, owner, w.thread)
	must(t, err)
	if want := fmt.Sprint([]library.ReplyBrief{{Kind: librarydomain.ReplyComment, Files: []media.FileRef{file}}, {Kind: librarydomain.ReplyAnswer}}); fmt.Sprint(replies) != want {
		t.Errorf("replies: %v, want %s", replies, want)
	}

	if _, err := r.PostBefore(ctx, guest, w.thread, math.MaxInt32); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("another account reads a post: %v", err)
	}
	n, err := r.CountVersions(ctx, guest, w.thread, math.MaxInt32)
	must(t, err)
	none, err := r.ReplyBriefs(ctx, guest, w.thread)
	must(t, err)
	if n != 0 || len(none) != 0 {
		t.Errorf("another account counts %d versions and %d replies", n, len(none))
	}
}
