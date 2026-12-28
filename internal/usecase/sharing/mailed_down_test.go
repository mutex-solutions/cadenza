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
	look, err := f.Sharing.LookInvite(ctx, token)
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
	if _, err := f.Sharing.LookInvite(ctx, token); err != nil {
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
