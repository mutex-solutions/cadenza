package sharing_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// takesDown has an admin take the address that ends in path down.
func (f *fixture) takesDown(path string) {
	f.Sharing.UseTakedowns(func(link string) bool { return strings.HasSuffix(link, path) })
}

func (f *fixture) restores() { f.Sharing.UseTakedowns(func(string) bool { return false }) }

// noInvitation checks that the link in an email says it is no more, to whoever
// looks at it and to the person it is for.
func (f *fixture) noInvitation(t *testing.T, who kernel.OwnerID, token string) {
	t.Helper()
	look, err := f.Sharing.LookInvite(ctx, "", token)
	wantKind(t, err, kernel.KindNotFound, "looking at it")
	if look != (sharing.InviteLook{}) {
		t.Errorf("it names %+v", look.From)
	}
	_, err = f.Sharing.ClaimInvite(ctx, who, token)
	wantKind(t, err, kernel.KindNotFound, "claiming it")
}

// A mailed link that an admin took down ends its invitation, and restoring it
// brings the invitation back.
func TestATakenDownMailedLinkEndsItsInvitation(t *testing.T) {
	f := setup(t)
	id := f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID
	token := tokenIn(t, f.lastMail(t))
	f.takesDown("/l/" + id)
	f.noInvitation(t, f.bao, token)
	for _, decision := range []string{sharingdomain.ShareAcceptOnce, sharingdomain.ShareAcceptAlways, sharingdomain.ShareDecline} {
		_, err := f.Sharing.Decide(ctx, f.bao, f.artifact, decision)
		wantKind(t, err, kernel.KindNotFound, decision)
	}
	wants(t, "Shared with Bao", f.originals(t, f.bao), []string{})
	must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true))
	wants(t, "Bao reads after Always accept", f.reads(t, f.bao), "")
	f.restores()
	if _, err := f.Sharing.LookInvite(ctx, "", token); err != nil {
		t.Errorf("once restored: %v", err)
	}
	wants(t, "Shared with Bao once restored", f.originals(t, f.bao), []string{"request view"})
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
}

// A no can't be taken back while the link is down.
func TestADeclineStaysWhileItsLinkIsDown(t *testing.T) {
	f := setup(t)
	id := f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID
	f.decides(t, f.bao, sharingdomain.ShareDecline)
	f.takesDown("/l/" + id)
	_, err := f.Sharing.Undo(ctx, f.bao, f.artifact)
	wantKind(t, err, kernel.KindNotFound, "undoing the no")
}

// stepping is a clock that is a millisecond later each time it is read, as a
// real one is between the start of a request and its change.
type stepping struct{ *kernel.FakeClock }

func (c stepping) Now() time.Time {
	c.Advance(time.Millisecond)
	return c.FakeClock.Now()
}

// The no stays, and stays as it was stored, also when time goes on while the
// request is answered: once the link is restored it can be taken back and the
// invitation answered.
func TestADeclineStaysWhileItsLinkIsDownAsTimeGoesOn(t *testing.T) {
	f := setup(t)
	id := f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID
	f.decides(t, f.bao, sharingdomain.ShareDecline)
	before, err := f.Store.Sharing().GetSharePerson(ctx, f.artifact, f.bao)
	must(t, err)
	f.takesDown("/l/" + id)
	f.Sharing.UseClock(stepping{f.Clock})
	_, err = f.Sharing.Undo(ctx, f.bao, f.artifact)
	wantKind(t, err, kernel.KindNotFound, "undoing the no")
	after, err := f.Store.Sharing().GetSharePerson(ctx, f.artifact, f.bao)
	must(t, err)
	if after.State != before.State || !after.EndsAt.Equal(before.EndsAt) {
		t.Errorf("the row is now %s until %v, want %s until %v", after.State, after.EndsAt, before.State, before.EndsAt)
	}
	f.restores()
	wants(t, "Shared with Bao once restored", f.originals(t, f.bao), []string{})
	if _, err := f.Sharing.Undo(ctx, f.bao, f.artifact); err != nil {
		t.Fatalf("undoing the no once restored: %v", err)
	}
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.wantRole(t, "accepted once restored", f.bao, librarydomain.RoleView)
}

// Nothing waits for a new account whose only invitation was taken down.
func TestATakenDownMailedLinkIsNotOfferedToANewAccount(t *testing.T) {
	f := setup(t)
	id := f.gives(t, "new@acme.dev", librarydomain.RoleView).LinkID
	token := tokenIn(t, f.lastMail(t))
	f.takesDown("/l/" + id)
	dan, _ := f.Member(t, "new@acme.dev", account.RoleMember)
	f.Sharing.OfferWaiting(ctx, dan)
	f.noInvitation(t, dan, token)
	f.restores()
	wants(t, "Shared with the new account", f.originals(t, dan), []string{})
}

// Who came in by the link keeps the artifact; the email leads nowhere.
func TestWhoCameInByALinkStaysWhenItIsTakenDown(t *testing.T) {
	f := setup(t)
	id := f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID
	token := tokenIn(t, f.lastMail(t))
	f.accept(t, f.bao, token)
	f.takesDown("/l/" + id)
	f.noInvitation(t, f.bao, token)
	f.wantRole(t, "taken down", f.bao, librarydomain.RoleView)
}

// Of somebody invited by handle and by email only the invitation by email ends:
// the other waits with its own role and its own end.
func TestATakenDownMailedLinkLeavesTheInvitationByHandle(t *testing.T) {
	f := setup(t)
	f.gives(t, "@bao", librarydomain.RoleView)
	id := f.gives(t, "bao@example.com", librarydomain.RoleEdit).LinkID
	wants(t, "before", f.originals(t, f.bao), []string{"request edit"})
	f.takesDown("/l/" + id)
	wants(t, "taken down", f.originals(t, f.bao), []string{"request view"})
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.wantRole(t, "accepted", f.bao, librarydomain.RoleView)
}

// The link in the email doesn't take over from an invitation by handle that ended.
func TestATakenDownMailedLinkDoesNotOutlastTheInvitationByHandle(t *testing.T) {
	f := setup(t)
	_, err := f.Sharing.Give(ctx, library.Caller{Account: f.ana}, f.artifact,
		sharing.GiveInput{To: "@bao", Role: librarydomain.RoleView, EndsAt: kernel.Millis(f.Clock.Now().Add(time.Hour))})
	must(t, err)
	id := f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID
	f.Clock.Advance(2 * time.Hour)
	f.takesDown("/l/" + id)
	wants(t, "Shared with Bao", f.originals(t, f.bao), []string{})
	_, err = f.Sharing.Decide(ctx, f.bao, f.artifact, sharingdomain.ShareAcceptOnce)
	wantKind(t, err, kernel.KindNotFound, "the answer")
}

// The owner's list says of an invitation by email that its link was taken down,
// and still calls it invited, which is all that older apps know.
func TestTheOwnerSeesThatAMailedLinkWasTakenDown(t *testing.T) {
	f := setup(t)
	id := f.gives(t, "new@acme.dev", librarydomain.RoleView).LinkID
	f.gives(t, "@bao", librarydomain.RoleView)
	down := func() map[string]bool {
		t.Helper()
		out := map[string]bool{}
		for _, p := range f.sharing(t, f.ana).People {
			if p.State != librarydomain.ShareInvited {
				t.Errorf("%+v is not invited any more", p)
			}
			out[p.To] = p.TakenDown
		}
		return out
	}
	wants(t, "before", down(), map[string]bool{"new@acme.dev": false, "": false})
	f.takesDown("/l/" + id)
	wants(t, "taken down", down(), map[string]bool{"new@acme.dev": true, "": false})
	if again := f.gives(t, "new@acme.dev", librarydomain.RoleView); !again.TakenDown {
		t.Errorf("given again it says %+v", again)
	}
	f.restores()
	wants(t, "restored", down(), map[string]bool{"new@acme.dev": false, "": false})
}

// Somebody invited by handle and by email who accepts while the link is down has
// the role of the email, when that is higher, once an admin restores the link.
func TestARestoredLinkGivesItsHigherRole(t *testing.T) {
	accepted := func(t *testing.T, role string) (*fixture, string) {
		f := setup(t)
		f.gives(t, "@bao", librarydomain.RoleView)
		id := f.gives(t, "bao@example.com", role).LinkID
		f.takesDown("/l/" + id)
		f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
		f.wantRole(t, "accepted while it is down", f.bao, librarydomain.RoleView)
		must(t, f.Sharing.TellReaders(ctx, "/l/"+id))
		f.wantRole(t, "told that it is down", f.bao, librarydomain.RoleView)
		return f, id
	}
	restore := func(t *testing.T, f *fixture, id string) {
		t.Helper()
		f.restores()
		must(t, f.Sharing.TellReaders(ctx, "/l/"+id))
	}
	t.Run("higher", func(t *testing.T) {
		f, id := accepted(t, librarydomain.RoleEdit)
		ana, bao := f.told(t, f.ana, sharingdomain.EventSharingChanged), f.told(t, f.bao, sharingdomain.EventSharedChanged)
		restore(t, f, id)
		f.wantRole(t, "restored", f.bao, librarydomain.RoleEdit)
		if f.told(t, f.ana, sharingdomain.EventSharingChanged) == ana || f.told(t, f.bao, sharingdomain.EventSharedChanged) == bao {
			t.Error("their apps don't hear of the new role")
		}
		ana = f.told(t, f.ana, sharingdomain.EventSharingChanged)
		restore(t, f, id)
		if n := f.told(t, f.ana, sharingdomain.EventSharingChanged); n != ana {
			t.Errorf("a second time it says %d things more", n-ana)
		}
	})
	t.Run("opened again after that", func(t *testing.T) {
		f := setup(t)
		f.gives(t, "@bao", librarydomain.RoleView)
		id := f.gives(t, "bao@example.com", librarydomain.RoleEdit).LinkID
		token := tokenIn(t, f.lastMail(t))
		f.takesDown("/l/" + id)
		f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
		f.restores()
		_, err := f.Sharing.ClaimInvite(ctx, f.bao, token)
		must(t, err)
		f.wantRole(t, "opened again", f.bao, librarydomain.RoleEdit)
	})
	t.Run("the owner chose another since", func(t *testing.T) {
		f, id := accepted(t, librarydomain.RoleEdit)
		for _, role := range []string{librarydomain.RoleEdit, librarydomain.RoleView} {
			_, err := f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana}, f.artifact, string(f.bao), sharing.PersonSet{Role: role})
			must(t, err)
		}
		restore(t, f, id)
		f.wantRole(t, "restored", f.bao, librarydomain.RoleView)
	})
	t.Run("removed since", func(t *testing.T) {
		f, id := accepted(t, librarydomain.RoleEdit)
		_, err := f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana}, f.artifact, string(f.bao), sharing.PersonSet{Removed: true})
		must(t, err)
		restore(t, f, id)
		f.wantRole(t, "restored", f.bao, "")
	})
	t.Run("the email's invitation had ended", func(t *testing.T) {
		f := setup(t)
		f.gives(t, "@bao", librarydomain.RoleView)
		out, err := f.Sharing.Give(ctx, library.Caller{Account: f.ana}, f.artifact,
			sharing.GiveInput{To: "bao@example.com", Role: librarydomain.RoleEdit, EndsAt: kernel.Millis(f.Clock.Now().Add(time.Hour))})
		must(t, err)
		f.Clock.Advance(2 * time.Hour)
		f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
		f.takesDown("/l/" + out.With.LinkID)
		restore(t, f, out.With.LinkID)
		f.wantRole(t, "restored", f.bao, librarydomain.RoleView)
	})
}

// The person's apps read their list again when the link goes down or comes back.
func TestTakingAMailedLinkDownRefreshesThePersonsApps(t *testing.T) {
	f := setup(t)
	id := f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID
	before := f.told(t, f.bao, sharingdomain.EventSharedChanged)
	must(t, f.Sharing.TellReaders(ctx, "/l/"+id))
	if n := f.told(t, f.bao, sharingdomain.EventSharedChanged) - before; n != 1 {
		t.Errorf("%d events for Bao, want 1", n)
	}
}

// So do the apps of somebody who came in by the link, left and followed its
// email again: their invitation waits, and goes and comes back with the link.
func TestTakingAUsedMailedLinkDownRefreshesWhoWaitsAgain(t *testing.T) {
	f := setup(t)
	id := f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID
	token := tokenIn(t, f.lastMail(t))
	f.accept(t, f.bao, token)
	f.leaves(t, f.bao)
	_, err := f.Sharing.ClaimInvite(ctx, f.bao, token)
	must(t, err)
	wants(t, "it waits again", f.originals(t, f.bao), []string{"request view"})
	for _, down := range []bool{true, false} {
		f.restores()
		if down {
			f.takesDown("/l/" + id)
		}
		before := f.told(t, f.bao, sharingdomain.EventSharedChanged)
		must(t, f.Sharing.TellReaders(ctx, "/l/"+id))
		if n := f.told(t, f.bao, sharingdomain.EventSharedChanged) - before; n != 1 {
			t.Errorf("taken down %v: %d events for Bao, want 1", down, n)
		}
	}
}

// The email about a copy says the same once an admin took the copy down.
func TestATakenDownCopyEndsItsInvitation(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "new@acme.dev")
	f.Sharing.FinishMail()
	token := tokenIn(t, f.Mail.Last().Text)
	dan, _ := f.Member(t, "new@acme.dev", account.RoleMember)
	f.takesDown(strings.TrimPrefix(sent.Link, f.BaseURL))
	f.noInvitation(t, dan, token)
	f.restores()
	if _, err := f.Sharing.ClaimInvite(ctx, dan, token); err != nil {
		t.Errorf("once restored: %v", err)
	}
	if got := f.shared(t, dan); len(got) != 1 {
		t.Errorf("once restored Dan has %+v", got)
	}
}
