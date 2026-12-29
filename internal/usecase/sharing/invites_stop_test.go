package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// "Stop all invites" ends every open invitation to the address, whichever email
// it was pressed in: to make an account, to a copy and to an artifact, also by
// the other page the link in that email has. The owner's list doesn't tell.
func TestStoppingInvitesEndsEveryInvitationToTheAddress(t *testing.T) {
	const to = "new@acme.dev"
	for _, pressed := range []string{"account", "copy", "artifact"} {
		t.Run(pressed, func(t *testing.T) {
			f := setup(t)
			joining, err := f.Accounts.Invite(ctx, f.ana, account.InviteInput{Email: to})
			must(t, err)
			_, join, _ := strings.Cut(joining.Link, account.InvitePath)
			f.sendOf(t, f.publish(t, ""), to)
			ofCopy := tokenIn(t, f.lastMail(t))
			f.gives(t, to, librarydomain.RoleView)
			ofArtifact := tokenIn(t, f.lastMail(t))
			before := f.listed(t)

			switch pressed {
			case "account":
				must(t, f.Accounts.StopInvites(ctx, join))
			case "copy":
				must(t, f.Sharing.StopInvites(ctx, ofCopy))
			case "artifact":
				must(t, f.Sharing.StopInvites(ctx, ofArtifact))
			}

			_, err = f.Accounts.CheckInvite(ctx, join)
			wantKind(t, err, kernel.KindNotFound, "the invitation to make an account")
			dan, _ := f.Member(t, to, account.RoleMember)
			for what, token := range map[string]string{"copy": ofCopy, "artifact": ofArtifact} {
				_, err := f.Sharing.LookInvite(ctx, "", token)
				wantKind(t, err, kernel.KindNotFound, "looking at the invitation to the "+what)
				_, err = f.Sharing.ClaimInvite(ctx, dan, token)
				wantKind(t, err, kernel.KindNotFound, "claiming the invitation to the "+what)
			}
			f.refused(t, "the mailed link", dan, ofArtifact, kernel.KindNotFound, kernel.ReasonOff)
			_, err = f.Sharing.LookShareLink(ctx, "", ofArtifact)
			wantKind(t, err, kernel.KindNotFound, "the mailed link, signed out")
			f.Sharing.OfferWaiting(ctx, dan)
			wants(t, "waiting for the new account", f.originals(t, dan), []string{})
			wants(t, "the owner's list", f.listed(t), before)
		})
	}
}

// Who came in before they stopped all invites stays, and their link still leads
// them there; the invitations of others go on.
func TestStoppingInvitesKeepsWhoIsIn(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	baos := tokenIn(t, f.lastMail(t))
	f.gives(t, "chi@example.com", librarydomain.RoleView)
	chis := tokenIn(t, f.lastMail(t))
	f.accept(t, f.bao, baos)
	must(t, f.Sharing.StopInvites(ctx, baos))
	f.wantRole(t, "stopped", f.bao, librarydomain.RoleView)
	if it := f.accept(t, f.bao, baos); it.State != sharingdomain.ShareAccepted {
		t.Errorf("their own link says %+v", it)
	}
	f.accept(t, f.chi, chis)
	f.wantRole(t, "somebody else", f.chi, librarydomain.RoleView)
}

// An address with a quoted name stops invites for itself, not for others like it.
func TestStoppingInvitesToAQuotedNameStopsOnlyThatAddress(t *testing.T) {
	f := setup(t)
	const mai, bo = `"Mai Le"@acme.dev`, `"bo tran"@acme.dev`
	f.sendOf(t, f.publish(t, ""), mai)
	must(t, f.Sharing.StopInvites(ctx, tokenIn(t, f.lastMail(t))))
	before := f.mails()
	f.sendOf(t, f.publish(t, ""), mai)
	if f.mails() != before {
		t.Error("the address that stopped invites got another one")
	}
	f.sendOf(t, f.publish(t, ""), bo)
	if f.mails() != before+1 {
		t.Error("another address with a quoted name got no invite")
	}
}
