package sharing_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// mailed is the token in the last sign-in email.
func (f *fixture) mailed(t *testing.T) string {
	t.Helper()
	sent := f.SigninMail.Sent()
	_, rest, ok := strings.Cut(sent[len(sent)-1].Text, "#token=")
	if !ok {
		t.Fatalf("no link in %q", sent[len(sent)-1].Text)
	}
	token, _, _ := strings.Cut(strings.Fields(rest)[0], "&")
	return token
}

// joinsInvited makes an account from the server's own invitation, as its page does.
func (f *fixture) joinsInvited(t *testing.T, email string) kernel.OwnerID {
	t.Helper()
	inv, err := f.Accounts.Invite(ctx, f.ana, account.InviteInput{Email: email})
	must(t, err)
	c := access.Client{Binding: "their browser"}
	must(t, f.Signin.InviteEmailLink(ctx, c, strings.TrimPrefix(inv.Link, f.BaseURL+account.InvitePath)))
	g, err := f.Signin.EmailLinkFinish(ctx, c, f.mailed(t))
	must(t, err)
	return g.Device.Account
}

// waitsFor is what Shared with you lists for who, artifacts too.
func (f *fixture) waitsFor(t *testing.T, who kernel.OwnerID) []sharing.SharedItem {
	t.Helper()
	out, err := f.Sharing.SharedWhat(ctx, who, "", sharingdomain.ItemCopy+","+sharingdomain.ItemOriginal)
	must(t, err)
	return out.Items
}

// ownerSees is what Ana reads about who has her artifact and its copies.
func (f *fixture) ownerSees(t *testing.T) []any {
	t.Helper()
	x, err := f.Library.Resolve(ctx, library.Caller{Account: f.ana}, f.artifact, librarydomain.RoleOwner)
	must(t, err)
	all, err := f.Sharing.Sharing(ctx, x)
	must(t, err)
	return []any{all.People, all.Copies}
}

// What was shared with an address waits there once its owner joined by the
// server's invitation, without the link of the first email. It is a request
// like any other, who shared it sees no difference, and that link still works.
func TestWhatWasSharedWithAnAddressWaitsForWhoeverJoinsWithIt(t *testing.T) {
	for name, share := range map[string]func(*fixture){
		"the artifact": func(f *fixture) { f.gives(t, "new@acme.dev", librarydomain.RoleView); f.Sharing.FinishMail() },
		"a copy":       func(f *fixture) { f.send(t, "new@acme.dev") },
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			share(f)
			token := tokenIn(t, f.Mail.Last().Text)
			before := f.ownerSees(t)
			dan := f.joinsInvited(t, "new@acme.dev")
			got := f.waitsFor(t, dan)
			if len(got) != 1 || got[0].State != sharingdomain.ShareRequest {
				t.Fatalf("waiting for them: %+v", got)
			}
			if after := f.ownerSees(t); !reflect.DeepEqual(before, after) {
				t.Errorf("the owner learns that the address has an account now:\n%+v\n%+v", before, after)
			}
			if _, err := f.Sharing.ClaimInvite(ctx, dan, token); err != nil {
				t.Errorf("the link in the email: %v", err)
			}
			if again := f.waitsFor(t, dan); len(again) != 1 || again[0].ID != got[0].ID {
				t.Errorf("after the link: %+v", again)
			}
		})
	}
}

// An address somebody only typed brings them nothing: it can be anybody's.
// Once the link sent to it proved it, what waits there is theirs.
func TestATypedAddressBringsNothingBeforeItIsProved(t *testing.T) {
	f := setup(t)
	f.gives(t, "new@acme.dev", librarydomain.RoleView)
	f.Sharing.FinishMail()
	must(t, f.Signin.SetEmail(ctx, f.bao, "new@acme.dev"))
	f.Sharing.OfferWaiting(ctx, f.bao)
	if got := f.waitsFor(t, f.bao); len(got) != 0 {
		t.Fatalf("for an address that was only typed: %+v", got)
	}
	must(t, f.Signin.VerifyEmail(ctx, f.bao, f.mailed(t)))
	if got := f.waitsFor(t, f.bao); len(got) != 1 {
		t.Fatalf("once it is proved: %+v", got)
	}
}

// Every sign-in with a code proves the address again. It never asks a second
// time, brings nothing from somebody they blocked, or what was taken back.
func TestWhatWaitsIsOfferedOnce(t *testing.T) {
	f := setup(t)
	f.gives(t, "new@acme.dev", librarydomain.RoleView)
	f.send(t, "new@acme.dev")
	f.Sharing.FinishMail()
	dan := f.joinsInvited(t, "new@acme.dev")
	items := f.waitsFor(t, dan)
	if len(items) != 2 {
		t.Fatalf("waiting: %+v", items)
	}
	for _, it := range items {
		_, err := f.Sharing.Decide(ctx, dan, it.ID, sharingdomain.ShareDecline)
		must(t, err)
	}
	f.Sharing.OfferWaiting(ctx, dan)
	if got := f.waitsFor(t, dan); len(got) != 0 {
		t.Errorf("asked again after a no: %+v", got)
	}

	nobody := sharingdomain.SendersNobody
	eve, _ := f.Member(t, "eve@acme.dev", account.RoleMember)
	_, err := f.Sharing.SetPeople(ctx, eve, sharing.PeopleInput{WhoCanSend: &nobody})
	must(t, err)
	f.sendOf(t, f.publish(t, ""), "later@acme.dev")
	must(t, f.Signin.SetEmail(ctx, eve, "later@acme.dev"))
	must(t, f.Signin.VerifyEmail(ctx, eve, f.mailed(t)))
	if got := f.waitsFor(t, eve); len(got) != 0 {
		t.Errorf("somebody who takes nothing got %+v", got)
	}
}
