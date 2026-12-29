package storetest

// Whose an artifact's id is: an import can't take one that a deleted artifact
// keeps until its purge, or that another import takes at the same moment.

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func importIDTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"ImportDeletedID":     testImportDeletedID,
		"ImportSameIDAtOnce":  testImportSameIDAtOnce,
		"TextCountsForItsOwn": testTextCountsForItsOwner,
	}
}

// openedArtifact stores an artifact who opened from a file, with one version.
func openedArtifact(t *testing.T, s Store, who kernel.OwnerID, post string) *library.Thread {
	t.Helper()
	th, err := library.NewOwnerArtifact(who, librarydomain.KindUpload, "Plan", t0)
	must(t, err)
	must(t, s.Library().CreateThread(ctx, th))
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: post, Owner: who, ThreadID: th.ID, Seq: 1, RetryID: post,
		Summary: "four", SummaryHTML: "<p>four</p>", CreatedAt: t0}))
	must(t, s.Settings().SetSetting(ctx, "file_origin:"+string(who)+":"+th.ID, "{}"))
	return th
}

// withPost is rows with another id for their one version, which is the seq-th.
func withPost(rows map[string][]account.Row, post string, seq int) []account.Table {
	p := account.Row{}
	for k, v := range rows["posts"][0] {
		p[k] = v
	}
	p["id"], p["retry_id"], p["seq"] = post, post, json.Number(fmt.Sprint(seq))
	return tablesOf(map[string][]account.Row{"threads": rows["threads"], "posts": {p}, account.OriginsTable: rows[account.OriginsTable]})
}

func storedBytes(t *testing.T, s Store, who kernel.OwnerID) int64 {
	t.Helper()
	u, err := s.Account().Usage(ctx, who)
	must(t, err)
	all, err := s.Account().AllUsage(ctx)
	must(t, err)
	if all[who].Bytes != u.Bytes {
		t.Errorf("%s stores %d bytes, admins see %d", who, u.Bytes, all[who].Bytes)
	}
	return u.Bytes
}

// A deleted artifact keeps its id until its purge, for everybody and with the
// answer a living one gives: its owner's room stays as it is, and undo works.
func testImportDeletedID(t *testing.T, s Store) {
	lib := s.Library()
	th := openedArtifact(t, s, owner, "p_1")
	rows, before := export(t, s, owner), storedBytes(t, s, owner)
	living := s.Archive().ImportRows(ctx, mover, nil, withPost(rows, "p_2", 2))
	must(t, lib.RemoveArtifact(ctx, th, t0))
	for _, who := range []kernel.OwnerID{mover, owner} {
		err := s.Archive().ImportRows(ctx, who, nil, withPost(rows, "p_2", 2))
		if !kernel.Is(err, kernel.KindConflict) || living == nil || err.Error() != living.Error() {
			t.Errorf("%s imports a deleted artifact's id: %v, a living one's: %v; want the same conflict", who, err, living)
		}
	}
	if got := storedBytes(t, s, owner); got != before {
		t.Errorf("the deleted artifact's owner stores %d bytes, want %d", got, before)
	}
	theirs := openedArtifact(t, s, mover, "p_3")
	must(t, libraryOver(lib).Restore(ctx, owner, th.ID))
	for who, id := range map[kernel.OwnerID]string{owner: th.ID, mover: theirs.ID} {
		posts, err := lib.ListPosts(ctx, who, id)
		if err != nil || len(posts) != 1 || storedBytes(t, s, who) != before {
			t.Errorf("%s has %d versions and %d bytes, %v; want 1 and %d", who, len(posts), storedBytes(t, s, who), err, before)
		}
	}
	// Once it is removed for good, its export can come back.
	must(t, lib.RemoveArtifact(ctx, th, t0))
	_, err := lib.PurgeArtifact(ctx, owner, th.ID, library.ContentFiles{})
	must(t, err)
	must(t, s.Archive().ImportRows(ctx, owner, nil, tablesOf(rows)))
	if got := storedBytes(t, s, owner); got != before {
		t.Errorf("after the purge the import takes %d bytes, want %d", got, before)
	}
}

// Of two accounts that import one id at the same moment, one gets it.
func testImportSameIDAtOnce(t *testing.T, s Store) {
	th := openedArtifact(t, s, owner, "p_1")
	rows := export(t, s, owner)
	must(t, s.Library().RemoveArtifact(ctx, th, t0))
	_, err := s.Library().PurgeArtifact(ctx, owner, th.ID, library.ContentFiles{})
	must(t, err)
	var wg sync.WaitGroup
	errs, start := make([]error, 2), make(chan struct{})
	for i := range errs {
		wg.Go(func() {
			<-start
			errs[i] = s.Archive().ImportRows(ctx, kernel.OwnerID(fmt.Sprintf("o_at_once_%d", i)), nil, withPost(rows, fmt.Sprintf("p_at_once_%d", i), i+1))
		})
	}
	close(start)
	wg.Wait()
	if errs[0] != nil {
		errs[0], errs[1] = errs[1], errs[0]
	}
	if errs[0] != nil || !kernel.Is(errs[1], kernel.KindConflict) {
		t.Fatalf("two imports of one id: %v and %v, want one done and one conflict", errs[0], errs[1])
	}
}

// ImportWaitsForID checks an import that finds an id free and then waits for
// first, another account's import of it that isn't committed yet. hold runs
// first in a transaction and returns its commit; waiting returns once the
// second waits. With gone, first deletes the artifact again before it commits.
func ImportWaitsForID(t *testing.T, s Store, gone bool, hold func(first kernel.OwnerID, tables []account.Table, gone string) (commit func()), waiting func()) {
	th := openedArtifact(t, s, owner, "p_1")
	rows := export(t, s, owner)
	must(t, s.Library().RemoveArtifact(ctx, th, t0))
	_, err := s.Library().PurgeArtifact(ctx, owner, th.ID, library.ContentFiles{})
	must(t, err)
	deleted := ""
	if gone {
		deleted = th.ID
	}
	commit := hold(owner, withPost(rows, "p_first", 1), deleted)
	second := make(chan error, 1)
	go func() {
		second <- s.Archive().ImportRows(context.WithoutCancel(ctx), mover, nil, withPost(rows, "p_second", 2))
	}()
	waiting()
	commit()
	if err := <-second; !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("the second import of one id: %v, want a conflict", err)
	}
	if got := export(t, s, mover); len(got) != 0 {
		t.Errorf("a refused import wrote %d tables", len(got))
	}
}

// Only its own versions count for an account, also when somebody else has an
// artifact with the id of one it deleted, as servers before this check allowed.
func testTextCountsForItsOwner(t *testing.T, s Store) {
	th := openedArtifact(t, s, owner, "p_1")
	one := storedBytes(t, s, owner)
	must(t, s.Library().RemoveArtifact(ctx, th, t0))
	theirs := *th
	theirs.Owner = mover
	must(t, s.Library().CreateThread(ctx, &theirs))
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: "p_2", Owner: mover, ThreadID: th.ID, Seq: 2, RetryID: "p_2",
		Summary: "longer", SummaryHTML: "<p>longer</p>", CreatedAt: t0}))
	must(t, s.Settings().SetSetting(ctx, "file_origin:"+string(mover)+":"+th.ID, "{}"))
	if got := storedBytes(t, s, owner); got != one {
		t.Errorf("the account that deleted its artifact stores %d bytes, want %d", got, one)
	}
	if got := storedBytes(t, s, mover); got != one+4 {
		t.Errorf("the other account stores %d bytes, want %d", got, one+4)
	}
}
