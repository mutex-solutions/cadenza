package storetest

import (
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testSearchFollowsTitle renames a thread (title only, then again after a
// post added block names): search finds it by its new words only.
func testSearchFollowsTitle(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "Alpha report", t0)
	must(t, r.CreateThread(ctx, th))
	found := func(q string) bool {
		return slices.Contains(walk(t, s, library.Filter{Words: library.SearchWords(q)}, 10), th.ID)
	}
	if !found("alpha") {
		t.Fatal("not found by its first title")
	}
	th.Title = "Bravo summary"
	must(t, r.UpdateThread(ctx, th))
	if found("alpha") || found("report") || !found("bravo") || !found("summary") {
		t.Fatal("after a rename search must find the new title's words only")
	}
	must(t, r.CreatePost(ctx, &library.Post{ID: "p_t1", Owner: owner, ThreadID: th.ID, Seq: 1, SessionID: sID, RetryID: "rt1",
		CreatedAt: t0, Attachments: []library.Attachment{{Index: 0, Template: "checklist"}}}))
	th.Title = "Charlie"
	must(t, r.UpdateThread(ctx, th))
	if found("bravo") || !found("charlie") || !found("checklist") {
		t.Fatal("a rename after block names keeps the block names and drops the old title")
	}
}

// testLongestTitle keeps the largest titles whole and finds them by a word:
// one of joined emoji, one of a single long word.
func testLongestTitle(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	for _, long := range []string{strings.Repeat("👨\u200d👩\u200d👧\u200d👦", 200), strings.Repeat("e\u0323\u0304\u0301\u0308", 200)} {
		title := kernel.ClipTitle(textform.Compose("Holiday "+long), library.MaxTitle)
		if len(title) < 1600 {
			t.Fatalf("a title of %d bytes shows nothing", len(title))
		}
		th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, title, t0)
		must(t, r.CreateThread(ctx, th))
		got, err := r.GetThread(ctx, owner, th.ID)
		must(t, err)
		if got.Title != title || !slices.Contains(walk(t, s, library.Filter{Words: library.SearchWords("holiday")}, 10), th.ID) {
			t.Errorf("a title of %d bytes is %d bytes, or isn't found", len(title), len(got.Title))
		}
	}
}
