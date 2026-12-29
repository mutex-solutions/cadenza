package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// stops has Bao press "Stop all invites" in the last email.
func (f *fixture) stops(t *testing.T) {
	t.Helper()
	must(t, f.Sharing.StopInvites(ctx, tokenIn(t, f.lastMail(t))))
}

// Stopping all invites also ends an invitation that waits for the account with
// the address. The owner's list says the same as before.
func TestStoppingInvitesEndsWhatWaitsForTheAccount(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleEdit)
	before, told := f.listed(t), f.told(t, f.bao, sharingdomain.EventSharedChanged)
	f.stops(t)
	wants(t, "Shared with Bao", f.originals(t, f.bao), []string{})
	for _, decision := range []string{sharingdomain.ShareAcceptOnce, sharingdomain.ShareAcceptAlways, sharingdomain.ShareDecline} {
		_, err := f.Sharing.Decide(ctx, f.bao, f.artifact, decision)
		wantKind(t, err, kernel.KindNotFound, decision)
	}
	must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true))
	f.wantRole(t, "after Always accept", f.bao, "")
	wants(t, "the owner's list", f.listed(t), before)
	if f.told(t, f.bao, sharingdomain.EventSharedChanged) == told {
		t.Error("Bao's apps don't hear of it")
	}
}

// An invitation by handle stays, with its own role.
func TestStoppingInvitesLeavesTheInvitationByHandle(t *testing.T) {
	f := setup(t)
	f.gives(t, "@bao", librarydomain.RoleView)
	f.gives(t, "bao@example.com", librarydomain.RoleEdit)
	before := f.listed(t)
	f.stops(t)
	wants(t, "Shared with Bao", f.originals(t, f.bao), []string{"request view"})
	wants(t, "the owner's list", f.listed(t), before)
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.wantRole(t, "accepted", f.bao, librarydomain.RoleView)
}

// A no to an invitation that was stopped since can't be taken back.
func TestANoStaysOnceInvitesAreStopped(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	f.decides(t, f.bao, sharingdomain.ShareDecline)
	f.stops(t)
	_, err := f.Sharing.Undo(ctx, f.bao, f.artifact)
	wantKind(t, err, kernel.KindNotFound, "undoing the no")
}

// A new invitation to the address doesn't come up either, also beside one by
// handle; one by handle does.
func TestAStoppedAddressIsNotAskedAgain(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	f.stops(t)
	first := f.artifact
	f.artifact = f.publish(t, "")
	mails, asked := f.mails(), f.told(t, f.bao, sharingdomain.EventShareRequested)
	with := f.gives(t, "bao@example.com", librarydomain.RoleEdit)
	if with.State != librarydomain.ShareInvited || with.To != "bao@example.com" || with.LinkID == "" {
		t.Errorf("the owner reads %+v", with)
	}
	wants(t, "Shared with Bao", f.originals(t, f.bao), []string{})
	if f.mails() != mails || f.told(t, f.bao, sharingdomain.EventShareRequested) != asked {
		t.Error("Bao hears of it")
	}
	f.gives(t, "@bao", librarydomain.RoleView)
	wants(t, "by handle after the address", f.originals(t, f.bao), []string{"request view"})
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.wantRole(t, "accepted", f.bao, librarydomain.RoleView)

	f.artifact = f.publish(t, "")
	f.gives(t, "@bao", librarydomain.RoleView)
	f.gives(t, "bao@example.com", librarydomain.RoleEdit)
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.wantRole(t, "by handle before the address", f.bao, librarydomain.RoleView)

	f.artifact = first
	f.gives(t, "@bao", librarydomain.RoleView)
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.wantRole(t, "the one that was stopped, by handle", f.bao, librarydomain.RoleView)
}

// Copies and pages given to the address end with it as well, and new ones stay
// away, unless Bao always accepts from Ana. Those by handle and what others
// were told stay.
func TestStoppingInvitesEndsCopiesAndPagesToTheAddress(t *testing.T) {
	p := hereOnly(t)
	byHandle := p.publish(t, "")
	p.sendOf(t, byHandle, "@bao")
	sent := p.send(t, "bao@example.com")
	page, both := p.make(t, sharing.PublishInput{}), p.make(t, sharing.PublishInput{})
	p.tell(t, page.ID, "bao@example.com")
	p.tell(t, page.ID, "chi@example.com")
	p.tell(t, both.ID, "bao@example.com")
	p.tell(t, both.ID, "@bao")
	has := func(who kernel.OwnerID) int {
		t.Helper()
		out, err := p.Sharing.SharedWithPages(ctx, who, "")
		must(t, err)
		return len(out.Items)
	}
	wants(t, "Bao before", has(p.bao), 4)
	must(t, p.Accounts.StopInvitesTo(ctx, "bao@example.com"))
	wants(t, "Bao has the copy and the page by handle", has(p.bao), 2)
	wants(t, "Chi keeps the page", has(p.chi), 1)
	list, err := p.Sharing.Copies(ctx, p.ana, p.artifact)
	must(t, err)
	for _, c := range list.Copies {
		if c.ID == sent.ID && c.State != sent.State {
			t.Errorf("Ana reads %q, before %q", c.State, sent.State)
		}
	}

	again := p.publish(t, "")
	if out := p.sendOf(t, again, "bao@example.com"); out.State != sharingdomain.CopyInvited {
		t.Errorf("sent again: %+v", out)
	}
	p.tell(t, page.ID, "bao@example.com")
	wants(t, "Bao after more to the address", has(p.bao), 2)
	p.sendOf(t, again, "@bao")
	p.tell(t, page.ID, "@bao")
	wants(t, "Bao after the same by handle", has(p.bao), 4)

	must(t, p.Sharing.Always(ctx, p.bao, string(p.ana), true))
	p.sendOf(t, p.publish(t, ""), "bao@example.com")
	wants(t, "Bao, who always accepts from Ana", has(p.bao), 5)
}

// allows has Bao allow invites to the address again.
func (f *fixture) allows(t *testing.T) {
	t.Helper()
	must(t, f.Accounts.AllowInvites(ctx, f.bao, "bao@example.com"))
}

// Once Bao allows invites again, what is given to the address asks as before,
// the same artifact too once Ana took it back. What the stop ended, or kept
// away, stays so.
func TestAllowingInvitesAgainBringsOnlyWhatIsGivenFromThenOn(t *testing.T) {
	f := setup(t)
	links := map[string]string{f.artifact: f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID}
	ended := tokenIn(t, f.lastMail(t))
	f.stops(t)
	f.artifact = f.publish(t, "")
	links[f.artifact] = f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID
	f.allows(t)

	f.Sharing.OfferWaiting(ctx, f.bao)
	wants(t, "Shared with Bao right after", f.originals(t, f.bao), []string{})
	f.refused(t, "the link the stop ended", f.bao, ended, kernel.KindNotFound, kernel.ReasonOff)
	_, err := f.Sharing.ClaimInvite(ctx, f.bao, ended)
	wantKind(t, err, kernel.KindNotFound, "claiming what the stop ended")

	mails := f.mails()
	f.artifact = f.publish(t, "")
	f.gives(t, "bao@example.com", librarydomain.RoleEdit)
	wants(t, "a new one", f.originals(t, f.bao), []string{"request edit"})
	if f.mails() != mails+1 {
		t.Errorf("%d emails, want one more than %d", f.mails(), mails)
	}
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	for again, link := range links {
		f.artifact = again
		_, err := f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana}, again, link, sharing.PersonSet{Removed: true})
		must(t, err)
		f.gives(t, "bao@example.com", librarydomain.RoleView)
		f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
		f.wantRole(t, "given again", f.bao, librarydomain.RoleView)
	}
}

// Copies and pages to the address come again too, the same ones as well.
func TestAllowingInvitesAgainBringsCopiesAndPages(t *testing.T) {
	p := hereOnly(t)
	first, page := p.publish(t, ""), p.make(t, sharing.PublishInput{})
	old := []string{p.sendOf(t, first, "bao@example.com").ID}
	p.tell(t, page.ID, "bao@example.com")
	must(t, p.Accounts.StopInvitesTo(ctx, "bao@example.com"))
	during := p.publish(t, "")
	old = append(old, p.sendOf(t, during, "bao@example.com").ID)
	has := func() int {
		t.Helper()
		out, err := p.Sharing.SharedWithPages(ctx, p.bao, "")
		must(t, err)
		return len(out.Items)
	}
	p.allows(t)
	p.Sharing.OfferWaiting(ctx, p.bao)
	wants(t, "right after", has(), 0)
	p.sendOf(t, p.publish(t, ""), "bao@example.com")
	wants(t, "a new copy", has(), 1)
	for _, id := range old {
		must(t, p.Sharing.RemoveCopy(ctx, p.ana, id))
	}
	p.sendOf(t, first, "bao@example.com")
	p.sendOf(t, during, "bao@example.com")
	wants(t, "the copies sent again", has(), 3)
	p.tell(t, page.ID, "bao@example.com")
	wants(t, "the page told again", has(), 4)
}

// The stop link in an old email works once more after they were allowed.
func TestAnOldEmailStopsInvitesAgain(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	old := tokenIn(t, f.lastMail(t))
	must(t, f.Sharing.StopInvites(ctx, old))
	f.allows(t)
	f.artifact = f.publish(t, "")
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	wants(t, "allowed", f.originals(t, f.bao), []string{"request view"})
	must(t, f.Sharing.StopInvites(ctx, old))
	wants(t, "stopped again", f.originals(t, f.bao), []string{})
	f.artifact = f.publish(t, "")
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	wants(t, "given after that", f.originals(t, f.bao), []string{})
}
