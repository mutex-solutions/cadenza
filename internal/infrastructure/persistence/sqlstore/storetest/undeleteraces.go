package storetest

// Undoing a delete at the same moment as what may end it or what it gives
// back. On Postgres the two really run side by side; both orders occur.

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// mustAll fails on the first error of a race's calls.
func mustAll(t *testing.T, sides ...[]error) {
	t.Helper()
	for _, errs := range sides {
		for p, err := range errs {
			if err != nil {
				t.Fatalf("pair %d: %v", p, err)
			}
		}
	}
}

// deletedWorks are agents' artifacts, each deleted after prepare ran on it.
func deletedWorks(t *testing.T, s Store, lib *library.Service, prepare func(w agentWork)) []agentWork {
	t.Helper()
	out := make([]agentWork, racePairs)
	for i := range out {
		out[i] = newAgentWork(t, s, fmt.Sprintf("Plan %d", i), false)
		if prepare != nil {
			prepare(out[i])
		}
		must(t, lib.Delete(ctx, owner, out[i].thread))
	}
	return out
}

// An undo against the purge: the artifact is there with all its posts, or
// gone with all of them. The undo runs on a clock just before the deadline
// and the purge on one just after, as when the undo was sent at the last
// moment.
func testUndeletePurgeRace(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	works := deletedWorks(t, s, lib, nil)
	over := func(at time.Time) *library.Service {
		return library.NewService(library.Deps{Store: s.Library(), Files: storedFiles{}, Renderer: plainText{},
			Clock: kernel.NewFakeClock(at), Publisher: eventlog.NewBus(0)})
	}
	undo, purge := over(t0.Add(library.DeleteGrace-time.Millisecond)), over(t0.Add(library.DeleteGrace))
	undone, swept := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) { undone[p] = undo.Restore(ctx, owner, works[p].thread) },
		func(p int) { _, swept[p] = purge.Sweep(ctx) })
	mustAll(t, swept)
	back := 0
	for p, w := range works {
		posts, err := s.Library().ListPosts(ctx, owner, w.thread)
		must(t, err)
		if undone[p] == nil {
			back++
			if len(posts) != 1 {
				t.Fatalf("pair %d: brought back with %d posts", p, len(posts))
			}
			wantOpenQuestions(t, s, w, 1)
			continue
		}
		wantNotFound(t, undone[p])
		if len(posts) != 0 {
			t.Fatalf("pair %d: purged, but %d posts are left", p, len(posts))
		}
	}
	t.Logf("%d of %d brought back", back, racePairs)
}

// An undo against revoking the session, or removing the machine, that its
// grant and rule name: no grant and no rule outlives the end.
func testUndeleteEndRaces(t *testing.T, s Store) {
	for _, remove := range []bool{false, true} {
		t.Run(fmt.Sprintf("remove %v", remove), func(t *testing.T) {
			svc, lib, readers := newRaceServices(s), libraryOver(s.Library()), newRacePairs(t, s)
			next := 0
			works := deletedWorks(t, s, lib, func(w agentWork) {
				grant(t, s, w.thread, permissiondomain.ScopeSession, readers[next].sessionID)
				if remove {
					grant(t, s, w.thread, permissiondomain.ScopeMachine, readers[next].machineID)
					rule, err := permissiondomain.NewRule(permissiondomain.RuleMachine, readers[next].machineID)
					must(t, err)
					must(t, s.Library().SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: w.thread, Rule: rule, UpdatedAt: t0}))
				}
				next++
			})
			undone, ended := make([]error, racePairs), make([]error, racePairs)
			raceSides(func(p int) { undone[p] = lib.Restore(ctx, owner, works[p].thread) },
				func(p int) { ended[p] = svc.end(readers[p], remove) })
			mustAll(t, undone, ended)
			for p, w := range works {
				wantGrants(t, s, w.thread)
				set, err := s.Library().GetArtifactSetting(ctx, owner, w.thread)
				must(t, err)
				if remove && set.Rule.Kind() != permissiondomain.RuleOwnerOnly {
					t.Fatalf("pair %d: rule %q names a removed machine", p, set.Rule.Kind())
				}
			}
		})
	}
	t.Run("the asker's machine", func(t *testing.T) {
		svc, lib := newRaceServices(s), libraryOver(s.Library())
		works := deletedWorks(t, s, lib, nil)
		undone, ended := make([]error, racePairs), make([]error, racePairs)
		raceSides(func(p int) { undone[p] = lib.Restore(ctx, owner, works[p].thread) },
			func(p int) { ended[p] = svc.access.RemoveMachine(ctx, owner, works[p].a.MachineID) })
		mustAll(t, undone, ended)
		for _, w := range works {
			wantOpenQuestions(t, s, w, 0)
		}
	})
}

// An undo against lowering the level: the grants the owner is shown as
// staying are all there are.
func testUndeleteLevelRace(t *testing.T, s Store) {
	svc, lib, readers := newRaceServices(s), libraryOver(s.Library()), newRacePairs(t, s)
	for p := range racePairs {
		_, err := svc.perms.SetLevel(ctx, owner, int(permissiondomain.LevelSameMachine))
		must(t, err)
		w := newAgentWork(t, s, fmt.Sprintf("Plan %d", p), false)
		grant(t, s, w.thread, permissiondomain.ScopeSession, readers[p].sessionID)
		must(t, lib.Delete(ctx, owner, w.thread))
		undone, lowered := make(chan error, 1), make(chan struct{})
		go func() {
			if p%2 == 0 {
				<-lowered // one of the two orders for sure, the other head on
			}
			undone <- lib.Restore(ctx, owner, w.thread)
		}()
		out, err := svc.perms.SetLevel(ctx, owner, int(permissiondomain.LevelOwnWork))
		close(lowered)
		must(t, err)
		must(t, <-undone)
		shown := map[string]bool{}
		for _, g := range out.Grants {
			shown[g.ID] = true
		}
		gs, err := s.Permission().ListGrants(ctx, owner, w.thread)
		must(t, err)
		for _, g := range gs {
			if !shown[g.ID] {
				t.Fatalf("round %d: grant %s came back after the level was lowered", p, g.ID)
			}
		}
	}
}

// An undo against taking back the reply that gave a grant.
func testUndeleteTakeBackRace(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	canvases, replies := make([]string, racePairs), make([]string, racePairs)
	for i := range canvases {
		canvases[i] = ownerCanvas(t, s, fmt.Sprintf("Rules %d", i)).ID
		replies[i] = attach(t, lib, newAgentWork(t, s, "Asks", false), canvases[i])
		must(t, lib.Delete(ctx, owner, canvases[i]))
	}
	undone, taken := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) { undone[p] = lib.Restore(ctx, owner, canvases[p]) },
		func(p int) { taken[p] = lib.TakeBack(ctx, owner, replies[p]) })
	mustAll(t, undone, taken)
	for _, id := range canvases {
		wantGrants(t, s, id)
	}
}

// An undo against dismissing a question: the count matches the questions.
func testUndeleteDismissRace(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	works := deletedWorks(t, s, lib, nil)
	undone, dismissed := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) { undone[p] = lib.Restore(ctx, owner, works[p].thread) },
		func(p int) { dismissed[p] = lib.Dismiss(ctx, owner, works[p].open) })
	mustAll(t, undone)
	for p, w := range works {
		if dismissed[p] == nil {
			wantOpenQuestions(t, s, w, 0)
			continue
		}
		wantNotFound(t, dismissed[p])
		wantOpenQuestions(t, s, w, 1)
	}
}

// Undo sent many times at once, as a double tap or a retry does.
func testUndeleteTwiceRace(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	c := ownerCanvas(t, s, "Notes")
	_, err := lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: c.ID, Title: "Notes", Body: "x"})
	must(t, err)
	before := ofArtifact(t, s)
	must(t, lib.Delete(ctx, owner, c.ID))
	errs := make([]error, raceCalls)
	parallel(func(i int) { errs[i] = lib.Restore(ctx, owner, c.ID) })
	mustAll(t, errs)
	wantSameRows(t, before, ofArtifact(t, s))
}

// Undos against agents' new artifacts for the last free places: never over
// the limit.
func testUndeleteQuotaRace(t *testing.T, s Store) {
	const limit = 5
	works := deletedWorks(t, s, libraryOver(s.Library()), nil)
	lib := limited(s, limit)
	undone, added := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) { undone[p] = lib.Restore(ctx, owner, works[p].thread) }, func(p int) {
		_, added[p] = lib.Ask(ctx, works[p].a, library.AskInput{Text: "next?", NewThread: true, RetryID: "next"})
	})
	for p := range works {
		for _, err := range []error{undone[p], added[p]} {
			if err != nil && !kernel.Is(err, kernel.KindForbidden) {
				t.Fatalf("pair %d: %v", p, err)
			}
		}
	}
	if n, err := s.Library().CountThreads(ctx, owner); err != nil || n != limit {
		t.Fatalf("%d artifacts, the limit is %d: %v", n, limit, err)
	}
}

// One upload sent many times at once, for the account's last place: every call
// gets the one artifact.
func testUploadRetryQuotaRace(t *testing.T, s Store) {
	haveAccount(s, owner)
	lib := limited(s, 1)
	file := media.FileRef{SHA256: strings.Repeat("a", 64), Size: 4, Type: media.TypePNG, Name: "a.png"}
	must(t, s.Files().SaveFile(ctx, &files.Record{Owner: owner, SHA256: file.SHA256, Size: file.Size, Type: file.Type, Name: file.Name, CreatedAt: t0}))
	errs, ids := make([]error, raceCalls), make([]string, raceCalls)
	parallel(func(i int) {
		out, err := lib.Upload(ctx, owner, library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{file}, RetryID: "once"})
		errs[i], ids[i] = err, out.ArtifactID
	})
	mustAll(t, errs)
	if slices.Sort(ids); ids[0] != ids[len(ids)-1] {
		t.Fatalf("one upload became %v", slices.Compact(ids))
	}
}

// Notes that become artifacts while others are begun: together they never pass
// the limit, and none that was begun is refused.
func testNoteQuotaRace(t *testing.T, s Store) {
	haveAccount(s, owner)
	const limit = racePairs + 2
	lib := limited(s, limit)
	begun := make([]library.DraftOutput, racePairs)
	for i := range begun {
		var err error
		begun[i], err = lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Note", Body: "words"})
		must(t, err)
	}
	published, more := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) {
		_, published[p] = lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: begun[p].ID, Revision: begun[p].Revision})
	}, func(p int) {
		_, more[p] = lib.SaveDraft(ctx, owner, library.DraftInput{Title: "More", Body: "words"})
	})
	mustAll(t, published)
	for _, err := range more {
		if err != nil && !kernel.Is(err, kernel.KindForbidden) {
			t.Fatal(err)
		}
	}
	n, err := s.Library().CountThreadsAndDrafts(ctx, owner)
	must(t, err)
	if threads, err := s.Library().CountThreads(ctx, owner); err != nil || n != limit || threads != racePairs {
		t.Fatalf("%d artifacts, %d with the notes begun, want %d and %d: %v", threads, n, racePairs, limit, err)
	}
}

// Deleting and undoing while a sweep purges another artifact with the same
// files: the version and the draft keep theirs at every moment.
func testUndeleteSharedRace(t *testing.T, s Store) {
	w := newFileWorld(s)
	var refs []media.FileRef
	ids, others := make([]string, racePairs), make([]string, racePairs)
	for i := range ids {
		posted, drafted := w.stored(t, fmt.Sprintf("posted %d", i)), w.stored(t, fmt.Sprintf("drafted %d", i))
		refs = append(refs, posted, drafted)
		ids[i], _ = w.canvas(t, posted, drafted)
		others[i], _ = w.artifact(t, posted, drafted)
		must(t, w.lib.Delete(ctx, owner, others[i]))
	}
	w.clock.Advance(library.DeleteGrace)
	undone, swept := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) {
		undone[p] = firstErr(w.lib.Delete(ctx, owner, ids[p]), w.lib.Restore(ctx, owner, ids[p]))
	}, func(p int) { _, swept[p] = w.lib.Sweep(ctx) })
	mustAll(t, undone, swept)
	w.wantKept(t, refs...)
	for p, id := range ids {
		if _, err := s.Library().ArtifactDraft(ctx, owner, id); err != nil {
			t.Fatalf("pair %d: %v", p, err)
		}
		wantNotFound(t, w.lib.Restore(ctx, owner, others[p])) // purged
	}
}

// A draft saved as its canvas is deleted: the undo brings back the text the
// save was told is stored.
func testUndeleteSaveRace(t *testing.T, s Store) {
	lib := libraryOver(s.Library())
	ids, drafts, from := make([]string, racePairs), make([]string, racePairs), int64(1)
	for i := range ids {
		ids[i] = ownerCanvas(t, s, fmt.Sprintf("Notes %d", i)).ID
		out, err := lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: ids[i], Title: "Notes", Body: "old"})
		must(t, err)
		drafts[i] = out.ID
	}
	saved, deleted := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) {
		_, saved[p] = lib.SaveDraft(ctx, owner, library.DraftInput{ID: drafts[p], Title: "Notes", Body: "new", Revision: &from})
	}, func(p int) { deleted[p] = lib.Delete(ctx, owner, ids[p]) })
	mustAll(t, deleted)
	for p, id := range ids {
		must(t, lib.Restore(ctx, owner, id))
		d, err := s.Library().ArtifactDraft(ctx, owner, id)
		must(t, err)
		want := "new"
		if saved[p] != nil {
			wantNotFound(t, saved[p])
			want = "old"
		}
		if d.Body != want {
			t.Fatalf("pair %d: draft %q, want %q", p, d.Body, want)
		}
	}
}
