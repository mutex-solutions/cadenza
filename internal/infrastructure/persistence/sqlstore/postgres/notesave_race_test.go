package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The owner's Remove, pressed while the person's save is being stored, waits
// for it; the save after it stores nothing.
func TestARemovalWaitsForASave(t *testing.T) {
	const ana, eve = kernel.OwnerID("o_ana"), kernel.OwnerID("o_eve")
	at := time.UnixMilli(1_800_000_000_000)
	ctx := context.Background()
	s := openEmpty(t)
	for _, id := range []kernel.OwnerID{ana, eve} {
		must(t, s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: string(id[2:]) + "@example.com", Role: account.RoleMember, CreatedAt: at}))
	}
	clock := kernel.NewFakeClock(at)
	service := func(st library.Store) *library.Service {
		return library.NewService(library.Deps{Store: st, Files: storedFiles{}, Renderer: plainText{}, Clock: clock, Publisher: eventlog.NewBus(0)})
	}
	lib := service(s.Library())
	d, err := lib.SaveDraft(ctx, ana, library.DraftInput{Title: "Trip", Body: "one"})
	must(t, err)
	out, err := lib.PublishDraft(ctx, ana, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	must(t, s.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: ana, ArtifactID: out.ArtifactID, Person: eve, Role: librarydomain.RoleEdit,
		State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: at, AcceptedAt: at}))
	x, err := lib.Resolve(ctx, library.Caller{Account: eve}, out.ArtifactID, librarydomain.RoleEdit)
	must(t, err)

	shares := sharing.NewService(sharing.Deps{Store: s.Sharing(), Artifacts: lib, Clock: clock, Publisher: eventlog.NewBus(0),
		Accounts: account.NewService(account.Deps{Store: s.Account(), Settings: s.Settings(), Archive: s.Archive(), Clock: clock})})
	ended, early := make(chan error, 1), false
	slow := service(writtenStore{s.Library(), func() {
		go func() {
			_, err := shares.SetSharePerson(ctx, library.Caller{Account: ana}, out.ArtifactID, string(eve), sharing.PersonSet{Removed: true})
			ended <- err
		}()
		early = endedOrWaits(ctx, t, s, ended)
	}})
	saved, err := slow.SaveNote(ctx, x, library.NoteSave{BaseVersion: 1, Body: "two"})
	must(t, err)
	must(t, <-ended)
	if early || saved.Version != 2 {
		t.Errorf("the removal was done while version %d was still being stored: %v", saved.Version, early)
	}
	if _, err := lib.SaveNote(ctx, x, library.NoteSave{BaseVersion: 2, Body: "three"}); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("a save after the removal: %v", err)
	}
	if posts, err := s.Library().ListPosts(ctx, ana, out.ArtifactID); err != nil || len(posts) != 2 {
		t.Errorf("%d versions: %v", len(posts), err)
	}
}
