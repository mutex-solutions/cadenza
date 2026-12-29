package sharing_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// cameAndLeft is Bao after he came in by the link in his email and left again.
func (f *fixture) cameAndLeft(t *testing.T) (linkID, token string) {
	t.Helper()
	f.canvas(t)
	linkID = f.gives(t, "bao@example.com", librarydomain.RoleView).LinkID
	token = tokenIn(t, f.lastMail(t))
	_, err := f.Sharing.ClaimInvite(ctx, f.bao, token)
	must(t, err)
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.leaves(t, f.bao)
	return linkID, token
}

// unpublishes switches the artifact's links off; the function it returns is Undo.
func (f *fixture) unpublishes(t *testing.T) (undo func()) {
	t.Helper()
	out, err := f.Sharing.Unpublish(ctx, f.ana, f.artifact, false)
	must(t, err)
	return func() {
		t.Helper()
		_, err := f.Sharing.Republish(ctx, f.ana, f.artifact, out.ClosedLinks)
		must(t, err)
	}
}

// stays checks that the page in the email is closed and that who gets nothing.
func (f *fixture) stays(t *testing.T, when string, who kernel.OwnerID, token string) {
	t.Helper()
	_, err := f.Sharing.LookInvite(ctx, "", token)
	wantKind(t, err, kernel.KindNotFound, when+", the page")
	_, err = f.Sharing.ClaimInvite(ctx, who, token)
	wantKind(t, err, kernel.KindNotFound, when+", Get it")
	f.wantRole(t, when, who, "")
}

// The page in an invitation's email opens again after Unpublish and Undo, for
// the person who came by it, with no new email.
func TestUndoOpensTheEmailedInvitationAgain(t *testing.T) {
	f := setup(t)
	_, token := f.cameAndLeft(t)
	mails := f.mails()
	undo := f.unpublishes(t)
	f.stays(t, "unpublished", f.bao, token)
	undo()
	if look, err := f.Sharing.LookInvite(ctx, "", token); err != nil || look.From.Handle != "ana" {
		t.Fatalf("after Undo: %+v %v", look, err)
	}
	for range 2 { // pressed twice
		_, err := f.Sharing.ClaimInvite(ctx, f.bao, token)
		must(t, err)
	}
	// Following it is no consent: they decide again.
	f.wantRole(t, "before the answer", f.bao, "")
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.wantRole(t, "after the answer", f.bao, librarydomain.RoleView)
	if n := f.mails(); n != mails {
		t.Errorf("%d emails, want %d", n, mails)
	}
}

// Nobody else gets in by a link that Undo opened, not even a later account with
// the same address: it belongs to who came by it.
func TestUndoOpensTheEmailedInvitationForNobodyElse(t *testing.T) {
	f := setup(t)
	_, token := f.cameAndLeft(t)
	f.unpublishes(t)()
	_, err := f.Sharing.ClaimInvite(ctx, f.chi, token)
	if !kernel.HasReason(err, kernel.ReasonOtherAddress) {
		t.Errorf("another address: %v", err)
	}
	must(t, f.Accounts.DeleteMember(ctx, f.ana, f.bao, "bao@example.com"))
	next, _ := f.Member(t, "bao@example.com", account.RoleMember)
	_, err = f.Sharing.ClaimInvite(ctx, next, token)
	wantKind(t, err, kernel.KindNotFound, "the same address, another account")
	f.wantRole(t, "another address", f.chi, "")
	f.wantRole(t, "the same address", next, "")
}

// Undo opens only what Unpublish closed: a link that ended another way stays
// closed.
func TestUndoLeavesAnEndedInvitationEnded(t *testing.T) {
	for name, end := range map[string]func(f *fixture, t *testing.T, link string){
		"the owner removed them": func(f *fixture, t *testing.T, _ string) {
			_, err := f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana}, f.artifact, string(f.bao), sharing.PersonSet{Removed: true})
			must(t, err)
		},
		"the link was deleted": func(f *fixture, t *testing.T, link string) {
			must(t, f.Store.Sharing().CloseMailedLink(ctx, link, f.Clock.Now()))
		},
		"the owner blocked them": func(f *fixture, t *testing.T, _ string) { must(t, f.Sharing.Block(ctx, f.ana, string(f.bao), true)) },
		"they blocked the owner": func(f *fixture, t *testing.T, _ string) { must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true)) },
		"its time ran out":       func(f *fixture, _ *testing.T, _ string) { f.Clock.Advance(365 * 24 * time.Hour) },
		"an admin closed it": func(f *fixture, t *testing.T, _ string) {
			_, err := f.Store.Sharing().TakeDownArtifact(ctx, f.ana, f.artifact, f.Clock.Now())
			must(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			link, token := f.cameAndLeft(t)
			if name == "the owner removed them" {
				f.accept(t, f.bao, token) // only somebody who is in can be removed
			}
			undo := f.unpublishes(t)
			end(f, t, link)
			undo()
			f.stays(t, "after Undo", f.bao, token)
		})
	}
}

// Somebody who comes back needs a place, as with a share link.
func TestComingBackByAnInvitationNeedsAPlace(t *testing.T) {
	f := setup(t)
	_, token := f.cameAndLeft(t)
	for i := range sharingdomain.MaxPeople {
		must(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: f.ana, ArtifactID: f.artifact, Person: kernel.OwnerID(fmt.Sprintf("o_%02d", i)),
			Role: librarydomain.RoleView, State: librarydomain.ShareIn, CameBy: sharing.CameByLink, CreatedAt: testkit.Start}))
	}
	if _, err := f.Sharing.ClaimInvite(ctx, f.bao, token); !kernel.HasReason(err, kernel.ReasonTooMany) {
		t.Errorf("a full artifact: %v", err)
	}
}

// An old email doesn't change what a newer invitation gives.
func TestAnOldInvitationKeepsTheRoleOfTheNewerOne(t *testing.T) {
	f := setup(t)
	f.canvas(t)
	f.gives(t, "bao@example.com", librarydomain.RoleEdit)
	token := tokenIn(t, f.lastMail(t))
	f.accept(t, f.bao, token)
	f.leaves(t, f.bao)
	f.gives(t, "@bao", librarydomain.RoleView)
	for _, answer := range []string{sharingdomain.ShareDecline, sharingdomain.ShareAcceptOnce} {
		_, err := f.Sharing.ClaimInvite(ctx, f.bao, token)
		must(t, err)
		f.decides(t, f.bao, answer)
	}
	f.wantRole(t, "by the newer one", f.bao, librarydomain.RoleView)
}
