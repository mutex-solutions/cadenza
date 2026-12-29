package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// movesAway has who, known as before, block owner and then take now.
func movesAway(t *testing.T, s Store, who kernel.OwnerID, before, now string) {
	t.Helper()
	must(t, s.Sharing().SaveProfile(ctx, handled(who, before)))
	must(t, s.Sharing().AddBlock(ctx, who, owner, at))
	p := handled(who, now)
	p.ChangedAt = at.Add(time.Hour)
	must(t, s.Sharing().AddOldHandle(ctx, sharingdomain.NewOldHandle(who, before, sharingdomain.HandleChanged, p.ChangedAt)))
	must(t, s.Sharing().SaveProfile(ctx, p))
}

// The library's rows name the sender of a copy by the handle its reader
// knows, on every page and in a search, as Blockers says it.
func testLibrarySenderKnown(t *testing.T, s Store) {
	movesAway(t, s, "o_sender", "sender.old", "sender.now")
	for _, id := range []string{"c_1", "c_2"} {
		addSharedCopy(t, s, sharedCopySpec{id: id, title: "Onboarding", delivery: sharingdomain.Accept, at: at})
	}
	check := func(when, want string) {
		t.Helper()
		for name, q := range map[string]library.PageQuery{
			"first page": {Limit: 1},
			"later page": {Limit: 1, After: &library.Cursor{UpdatedAt: kernel.Millis(at), ID: "c_2"}},
			"search":     {Limit: 5, Filter: library.Filter{Words: library.SearchWords("onboarding")}},
		} {
			rows, err := s.Library().LibraryPage(ctx, owner, q)
			must(t, err)
			if len(rows) == 0 {
				t.Errorf("%s, %s: no rows", when, name)
			}
			for _, r := range rows {
				if r.From == nil || r.From.Handle != want {
					t.Errorf("%s, %s: %s from %+v, want %q", when, name, r.ID, r.From, want)
				}
			}
		}
	}
	check("moved away", "sender.old")
	must(t, s.Sharing().PurgeOldHandles(ctx, at.Add(3*sharingdomain.UsedBeforeFor)))
	check("once the old handle is forgotten", "sender.old")
	must(t, s.Sharing().RemoveBlock(ctx, "o_sender", owner))
	check("without the block", "sender.now")
}

// Who wrote a version of the owner's artifact is named to the owner's agents,
// and wherever one person is named to another, by the handle the reader knows.
func testWriterKnown(t *testing.T, s Store) {
	withAccounts(t, s)
	id := note(t, s, "Trip")
	_, err := libraryOver(s.Library()).SaveNote(ctx, editor(t, s, owner, id, guest), library.NoteSave{BaseVersion: 1, Body: "two"})
	must(t, err)
	must(t, s.Permission().SetLevel(ctx, owner, permissiondomain.LevelEverything, t0))
	reader := permissiondomain.Viewer{Owner: owner, MachineID: "m_reader", SessionID: "s_reader"}
	must(t, s.Library().RecordRead(ctx, owner, reader.SessionID, library.ReadVersion{ArtifactID: id, Version: 1}, t0))
	movesAway(t, s, guest, "guest.old", "guest.now")
	check := func(when, want string) {
		t.Helper()
		ups, err := s.Library().ArtifactUpdates(ctx, reader, 10)
		must(t, err)
		if len(ups) != 1 || ups[0].AuthorHandle != want {
			t.Errorf("%s: updates %+v, want one by %q", when, ups, want)
		}
		for who, handle := range map[kernel.OwnerID]string{owner: want, "o_third": "guest.now"} {
			if p, err := s.Library().PersonName(ctx, who, guest); err != nil || p.Handle != handle || p.Label != "@"+handle {
				t.Errorf("%s: %s reads %+v (%v), want %q", when, who, p, err, handle)
			}
		}
	}
	check("moved away", "guest.old")
	must(t, s.Sharing().RemoveBlock(ctx, guest, owner))
	check("without the block", "guest.now")
}
