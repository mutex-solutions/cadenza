package storetest

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What a first share reads: posts in bounded pages from the newest, and the
// number of a version without posts that only ask; of this artifact and this
// owner only.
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
		posts, err := r.PostsBefore(ctx, owner, w.thread, before)
		must(t, err)
		if len(posts) == 0 {
			break
		}
		for _, p := range posts {
			if p.Seq >= before {
				t.Fatal("history cursor did not advance")
			}
			before = p.Seq
			got = append(got, fmt.Sprint(p.Seq, " ", p.Title, " ", p.Question, " ", len(p.Attachments)))
		}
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
	if posts, err := r.PostsBefore(ctx, guest, w.thread, math.MaxInt32); err != nil || len(posts) != 0 {
		t.Errorf("another account reads a post: %v", err)
	}
	n, err := r.CountVersions(ctx, guest, w.thread, math.MaxInt32)
	must(t, err)
	if n != 0 {
		t.Errorf("another account counts %d versions", n)
	}
	checkLargeVersionPage(t, r, w)
	checkRenderedText(t, r, w)
}

// The rendered text comes along and counts against the page bound.
func checkRenderedText(t *testing.T, r library.Store, w agentWork) {
	t.Helper()
	html := "<p>" + strings.Repeat("a", 1<<20) + "</p>"
	must(t, r.CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: w.thread, Seq: 6, Title: "Long", Summary: "a", SummaryHTML: html,
		SessionID: w.a.SessionID, RetryID: "r6", CreatedAt: t0}))
	page, err := r.PostsBefore(ctx, owner, w.thread, 7)
	must(t, err)
	if len(page) != 1 || page[0].Seq != 6 || page[0].SummaryHTML != html {
		t.Fatalf("%d posts on the page of a long text, want it alone with its rendered text", len(page))
	}
}

// Reading the view as well as the data must count against the page bound.
func checkLargeVersionPage(t *testing.T, r library.Store, w agentWork) {
	t.Helper()
	view := []byte(`{"text":"` + strings.Repeat("a", 1<<20) + `"}`)
	must(t, r.CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: w.thread, Seq: 5, Title: "Large",
		SessionID: w.a.SessionID, RetryID: "r5", CreatedAt: t0, Attachments: []library.Attachment{{Template: "note", Version: 1, Data: []byte(`{}`), View: view}}}))
	page, err := r.PostsBefore(ctx, owner, w.thread, 6)
	must(t, err)
	if len(page) != 1 || page[0].Seq != 5 || len(page[0].Attachments) != 1 || len(page[0].Attachments[0].View) != len(view) {
		t.Fatal("a large version must fit on a page of its own with the whole view")
	}
	rest, err := r.PostsBefore(ctx, owner, w.thread, page[0].Seq)
	must(t, err)
	if len(rest) != 3 || rest[0].Seq != 4 {
		t.Fatal("lost versions across a page boundary")
	}
}
