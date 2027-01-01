package storetest

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// noteSaveTests are saves of a note by people its owner lets edit it.
func noteSaveTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"NoteSaveOrRemove":        testNoteSaveOrRemove,
		"NoteSavesAtOnce":         testNoteSavesAtOnce,
		"NoteSaveAndDraft":        testNoteSaveAndDraft,
		"NoteSaveAfterOwner":      testNoteSaveAfterOwner,
		"NoteWrittenOn":           testNoteWrittenOn,
		"NoteSavesLimited":        testNoteSavesLimited,
		"NoteSavesBothWays":       testNoteSavesBothWays,
		"MemberAgentWriteOrClose": testMemberAgentWriteOrClose,
		"LeavingKeepsComments":    testLeavingKeepsCommentsButStopsDelivery,
		"MemberAgentUse":          testMemberAgentUse,
		"MemberUse":               testMemberUse,
		"MemberUseTime":           testMemberUseAfterWaiting,
	}
}

// remove takes who off the owner's artifact, with the locks of a removal.
func remove(s Store, id string, who kernel.OwnerID) error {
	return s.Sharing().InTx(ctx, func(r sharing.Repo) error {
		if err := library.LockBoth(ctx, r, owner, who); err != nil {
			return err
		}
		if err := r.HoldArtifact(ctx, owner, id); err != nil {
			return err
		}
		return r.SetShareState(ctx, opened(owner, id, who), librarydomain.ShareRemoved)
	})
}

func usedBy(t *testing.T, s Store, x library.Reach, at time.Time) (day, minute library.MemberUse) {
	t.Helper()
	must(t, s.Library().InTx(ctx, func(r library.Repo) (err error) {
		day, minute, err = r.AddMemberUse(ctx, x, at, library.MemberUse{})
		return err
	}))
	return day, minute
}

// A save beside the removal of the person: it is before it, or nothing of it
// is stored.
func testNoteSaveOrRemove(t *testing.T, s Store) {
	withAccounts(t, s)
	lib := libraryOver(s.Library())
	ids, xs := make([]string, racePairs), make([]library.Reach, racePairs)
	for i := range ids {
		ids[i] = note(t, s, fmt.Sprint("Trip ", i))
		xs[i] = editor(t, s, owner, ids[i], guest)
	}
	saved, removed := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) {
		_, saved[p] = lib.SaveNote(ctx, xs[p], library.NoteSave{BaseVersion: 1, Body: "theirs"})
	}, func(p int) {
		removed[p] = remove(s, ids[p], guest)
	})
	mustAll(t, removed)
	stored := 0
	for p, err := range saved {
		posts, perr := s.Library().ListPosts(ctx, owner, ids[p])
		must(t, perr)
		th, terr := s.Library().GetThread(ctx, owner, ids[p])
		must(t, terr)
		want := 1
		if err == nil {
			want = 2
			stored++
		} else {
			wantNotFound(t, err)
		}
		if len(posts) != want || th.Version() != want {
			t.Errorf("pair %d: %v, and the note has %d versions and says %d", p, err, len(posts), th.Version())
		}
	}
	if stored == 0 || stored == racePairs {
		t.Errorf("%d of %d were stored: both orders should occur", stored, racePairs)
	}
	if day, _ := usedBy(t, s, xs[0], t0); day.Versions != int64(stored) {
		t.Errorf("%d versions are counted and %d stored", day.Versions, stored)
	}
}

// Several people save from the same version at the same moment: one becomes
// the next version and the others are told that the note changed.
func testNoteSavesAtOnce(t *testing.T, s Store) {
	withAccounts(t, s)
	lib := libraryOver(s.Library())
	for round := range 6 {
		id := note(t, s, fmt.Sprint("Trip ", round))
		xs := []library.Reach{editor(t, s, owner, id, guest), editor(t, s, owner, id, third)}
		errs := make([]error, 6)
		concurrently(len(errs), func(i int) {
			_, errs[i] = lib.SaveNote(ctx, xs[i%2], library.NoteSave{BaseVersion: 1, Body: fmt.Sprint("writer", i)})
		})
		won := -1
		for i, err := range errs {
			switch {
			case err == nil && won < 0:
				won = i
			case err == nil:
				t.Errorf("round %d: %d and %d both saved", round, won, i)
			case !kernel.HasReason(err, kernel.ReasonStale):
				t.Errorf("round %d: %d is told %v", round, i, err)
			}
		}
		posts, err := s.Library().ListPosts(ctx, owner, id)
		must(t, err)
		if won < 0 || len(posts) != 2 || posts[1].Summary != fmt.Sprint("writer", won) || posts[1].Author != xs[won%2].Caller() {
			t.Errorf("round %d: %d won and the versions are %+v", round, won, posts)
		}
		for i := range errs {
			found, err := s.Library().LibraryFound(ctx, owner, []string{id}, []string{fmt.Sprint("writer", i)})
			must(t, err)
			if (len(found[id]) > 0) != (i == won) {
				t.Errorf("round %d: %d won but the index for writer%d has %v", round, won, i, found[id])
			}
		}
		latest, err := s.Library().LatestPost(ctx, owner, id)
		must(t, err)
		if !reflect.DeepEqual(*latest, posts[len(posts)-1]) {
			t.Errorf("round %d: the latest version is %+v", round, latest)
		}
	}
}

// The owner's draft, which saves itself, and a person's save at the same
// moment: neither text is lost, and no version covers the other's words.
func testNoteSaveAndDraft(t *testing.T, s Store) {
	withAccounts(t, s)
	lib := libraryOver(s.Library())
	ids, xs := make([]string, racePairs), make([]library.Reach, racePairs)
	drafts := make([]library.DraftOutput, racePairs)
	draft := func(p int, body string) error {
		in := library.DraftInput{ID: drafts[p].ID, ArtifactID: ids[p], BaseVersion: 1, Title: fmt.Sprint("Trip ", p), Body: body, Live: true, Revision: &drafts[p].Revision}
		out, err := lib.SaveDraft(ctx, owner, in)
		if err == nil {
			drafts[p] = out
		}
		return err
	}
	for p := range ids {
		ids[p] = note(t, s, fmt.Sprint("Trip ", p))
		xs[p] = editor(t, s, owner, ids[p], guest)
		must(t, draft(p, "text")) // what version 1 holds
		_, err := lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: drafts[p].ID, Revision: drafts[p].Revision, Keep: true})
		must(t, err)
	}
	theirs, owners := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) {
		_, theirs[p] = lib.SaveNote(ctx, xs[p], library.NoteSave{BaseVersion: 1, Body: "theirs"})
	}, func(p int) {
		owners[p] = draft(p, "the owner's")
	})
	for p := range ids {
		d, err := lib.Draft(ctx, owner, drafts[p].ID)
		must(t, err)
		posts, err := s.Library().ListPosts(ctx, owner, ids[p])
		must(t, err)
		got := fmt.Sprintf("%d versions, the last %q; the draft %q from version %d, dirty %v", len(posts), posts[len(posts)-1].Summary, d.Body, d.BaseVersion, d.Dirty)
		want := ""
		switch {
		case theirs[p] == nil && kernel.Is(owners[p], kernel.KindConflict):
			want = `2 versions, the last "theirs"; the draft "theirs" from version 2, dirty false`
		case owners[p] == nil && kernel.HasReason(theirs[p], kernel.ReasonWriting):
			want = `1 versions, the last "text"; the draft "the owner's" from version 1, dirty true`
		}
		if got != want {
			t.Errorf("pair %d: theirs %v, the owner's %v: %s", p, theirs[p], owners[p], got)
		}
	}
}

// While the owner writes, a person's save waits. A minute after they stopped,
// their text is kept as a version at once: nobody is told that they write now,
// and the save meets that version as any other.
func testNoteSaveAfterOwner(t *testing.T, s Store) {
	withAccounts(t, s)
	clock := kernel.NewFakeClock(t0)
	lib := libraryAt(s.Library(), clock)
	for name, change := range map[string]func(library.Reach) error{
		"save": func(x library.Reach) error {
			_, err := lib.SaveNote(ctx, x, library.NoteSave{BaseVersion: 2, Body: "theirs"})
			return err
		},
		"put back": func(x library.Reach) error {
			_, err := lib.PutBackAs(ctx, x, library.PutBackInput{Version: 1, BaseVersion: 2})
			return err
		},
	} {
		id := note(t, s, "Trip "+name)
		x := editor(t, s, owner, id, guest)
		_, err := lib.SaveNote(ctx, x, library.NoteSave{BaseVersion: 1, Body: "second"})
		must(t, err)
		in := library.DraftInput{ArtifactID: id, BaseVersion: 2, Title: "Trip", Body: "the owner's", Live: true, Revision: new(int64)}
		d, err := lib.SaveDraft(ctx, owner, in)
		must(t, err)
		texts := func() (out []string) {
			t.Helper()
			posts, err := s.Library().ListPosts(ctx, owner, id)
			must(t, err)
			for i := range posts {
				out = append(out, posts[i].Summary)
			}
			return out
		}
		clock.Advance(59 * time.Second)
		if err := change(x); !kernel.HasReason(err, kernel.ReasonWriting) || len(texts()) != 2 {
			t.Errorf("%s while the owner writes: %v, %q", name, err, texts())
		}
		clock.Advance(time.Second)
		if err := change(x); !kernel.Is(err, kernel.KindConflict) || kernel.HasReason(err, kernel.ReasonWriting) || !slices.Equal(texts(), []string{"text", "second", "the owner's"}) {
			t.Errorf("%s a minute after the owner stopped: %v, %q", name, err, texts())
		}
		out, err := lib.SaveNote(ctx, x, library.NoteSave{BaseVersion: 3, Body: "the owner's and theirs"})
		if err != nil || out.Version != 4 {
			t.Errorf("made from the owner's version it is taken: %+v %v", out, err)
		}
		now, err := lib.Draft(ctx, owner, d.ID)
		if err != nil || now.Dirty || now.Body != "the owner's and theirs" {
			t.Errorf("the owner goes on from it: %+v %v", now, err)
		}
	}
}

// Saves at the same moment in many notes count one after the other: exactly
// the allowed number is stored.
func testNoteSavesLimited(t *testing.T, s Store) {
	withAccounts(t, s)
	lib := libraryOver(s.Library())
	xs := make([]library.Reach, library.MemberVersions+6)
	for i := range xs {
		xs[i] = editor(t, s, owner, note(t, s, fmt.Sprint("Trip ", i)), guest)
	}
	errs := make([]error, len(xs))
	concurrently(len(xs), func(i int) {
		_, errs[i] = lib.SaveNote(ctx, xs[i], library.NoteSave{BaseVersion: 1, Body: "theirs"})
	})
	stored := 0
	for i, err := range errs {
		posts, perr := s.Library().ListPosts(ctx, owner, xs[i].ArtifactID())
		must(t, perr)
		if err == nil {
			stored++
		} else if !kernel.Is(err, kernel.KindRateLimited) {
			t.Errorf("save %d: %v", i, err)
		}
		if (len(posts) == 2) != (err == nil) {
			t.Errorf("save %d: %v, with %d versions", i, err, len(posts))
		}
	}
	if stored != library.MemberVersions {
		t.Errorf("%d saves were stored in a minute, want %d", stored, library.MemberVersions)
	}
}

// Two people save in each other's note at the same moment: neither waits for
// the other for ever.
func testNoteSavesBothWays(t *testing.T, s Store) {
	withAccounts(t, s)
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	lib := libraryOver(s.Library())
	xs := make([]library.Reach, 2*racePairs)
	for i := range xs {
		of, who := owner, guest
		if i%2 == 1 {
			of, who = guest, owner
		}
		d, err := lib.SaveDraft(ctx, of, library.DraftInput{Title: "Trip", Body: "text"})
		must(t, err)
		out, err := lib.PublishDraft(ctx, of, library.PublishDraftInput{ID: d.ID})
		must(t, err)
		xs[i] = editor(t, s, of, out.ArtifactID, who)
	}
	errs := make([]error, len(xs))
	concurrently(len(xs), func(i int) {
		_, errs[i] = lib.SaveNote(c, xs[i], library.NoteSave{BaseVersion: 1, Body: "theirs"})
	})
	mustAll(t, errs)
}

// What is counted is each person's with each owner, by day and by minute, and
// what is over is forgotten.
func testMemberUse(t *testing.T, s Store) {
	withAccounts(t, s)
	id := note(t, s, "Trip")
	a, b := editor(t, s, owner, id, guest), editor(t, s, owner, id, third)
	at := time.Date(2026, 12, 26, 23, 58, 30, 0, time.UTC)
	use := func(x library.Reach, at time.Time, n int64, wantDay, wantMinute int64) {
		t.Helper()
		must(t, s.Library().InTx(ctx, func(r library.Repo) error {
			day, minute, err := r.AddMemberUse(ctx, x, at, library.MemberUse{Bytes: 10 * n, Versions: n})
			if day != (library.MemberUse{Bytes: 10 * wantDay, Versions: wantDay}) || minute != (library.MemberUse{Bytes: 10 * wantMinute, Versions: wantMinute}) {
				t.Errorf("at %s: %+v in the day and %+v in the minute, want %d and %d", at, day, minute, wantDay, wantMinute)
			}
			return err
		}))
	}
	use(a, at, 1, 1, 1)
	use(a, at.Add(20*time.Second), 2, 3, 3)
	use(b, at, 1, 1, 1)
	use(a, at.Add(time.Minute), 1, 4, 1)
	use(a, at.Add(2*time.Minute), 1, 1, 1) // after midnight
	use(b, at, 1, 2, 2)
	use(a, at, 1, 1, 1) // the day before was forgotten, and b's was not
	// A save with an earlier time forgets nothing of the later day and minute.
	use(a, at.Add(2*time.Minute), 1, 2, 2)
}

// waitingStore gives every transaction its locks two minutes after it asked.
type waitingStore struct {
	library.Store
	clock *kernel.FakeClock
}

func (s waitingStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	s.clock.Advance(2 * time.Minute)
	return s.Store.InTx(ctx, fn)
}

// A change that waited for its locks past midnight counts on the day it is
// stored.
func testMemberUseAfterWaiting(t *testing.T, s Store) {
	withAccounts(t, s)
	x := editor(t, s, owner, note(t, s, "Trip"), guest)
	clock := kernel.NewFakeClock(time.Date(2026, 12, 26, 23, 59, 0, 0, time.UTC))
	lib := libraryAt(waitingStore{s.Library(), clock}, clock)
	counted := func(what string, versions int64) {
		t.Helper()
		if day, minute := usedBy(t, s, x, clock.Now()); day.Versions != versions || minute.Versions != 1 {
			t.Errorf("%s: %+v in the day and %+v in the minute", what, day, minute)
		}
	}
	_, err := lib.SaveNote(ctx, x, library.NoteSave{BaseVersion: 1, Body: "theirs"})
	must(t, err)
	counted("a save", 1)
	_, err = lib.PutBackAs(ctx, x, library.PutBackInput{Version: 1, BaseVersion: 2})
	must(t, err)
	counted("a version put back", 2)
}

// A version whose words were begun on an older one says so to everybody who
// reads the note: who wrote the lines it replaced can then be told. One made
// from the version right before it, or by an app that doesn't say, does not.
func testNoteWrittenOn(t *testing.T, s Store) {
	withAccounts(t, s)
	lib := libraryOver(s.Library())
	id := note(t, s, "Trip")
	x := editor(t, s, owner, id, guest)
	for _, in := range []library.NoteSave{
		{BaseVersion: 1, Body: "two", WrittenOn: 1},
		{BaseVersion: 2, Body: "three", WrittenOn: 1},
		{BaseVersion: 3, Body: "four"},
		{BaseVersion: 4, Body: "five", WrittenOn: 9},
		{BaseVersion: 5, Body: "six", WrittenOn: -1},
	} {
		_, err := lib.SaveNote(ctx, x, in)
		must(t, err)
	}
	d, err := lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: id, BaseVersion: 6, Title: "Trip", Body: "seven", Live: true, Revision: new(int64)})
	must(t, err)
	_, err = lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision, Keep: true, WrittenOn: 4})
	must(t, err)
	want := []int{0, 0, 1, 0, 0, 0, 4}
	mine, err := lib.ThreadView(ctx, owner, id)
	must(t, err)
	theirs, err := lib.OpenShared(ctx, x)
	must(t, err)
	for who, v := range map[string]library.ThreadView{"owner": mine, "guest": theirs} {
		var got []int
		for _, p := range v.Posts {
			got = append(got, p.BaseVersion)
		}
		if !slices.Equal(got, want) {
			t.Errorf("the %s reads versions made from %v, want %v", who, got, want)
		}
	}
}
