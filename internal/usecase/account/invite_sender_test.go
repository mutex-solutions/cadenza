package account_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// sentInvites are one admin's invitations: a link and one by email.
type sentInvites struct {
	id          kernel.OwnerID
	link, email string
	to          string
}

func invitesOf(t *testing.T, e *testkit.Env, name string) sentInvites {
	t.Helper()
	id, _ := e.Member(t, name+"@acme.dev", account.RoleAdmin)
	link, err := e.Signin.NewInviteLink(ctx, id, account.InviteLinkInput{People: 5, Days: 30})
	must(t, err)
	_, token, _ := strings.Cut(link.Link, "#token=")
	to := "for-" + name + "@acme.dev"
	mail, err := e.Accounts.Invite(ctx, id, account.InviteInput{Email: to})
	must(t, err)
	return sentInvites{id: id, link: token, email: tokenOf(t, mail.Link), to: to}
}

// stopped checks that nothing in by uses the invitations, with the sentence of
// any that ended, and that the admins' list shows them as ended.
func (in sentInvites) stopped(t *testing.T, e *testkit.Env, admin kernel.OwnerID) {
	t.Helper()
	before := accountCount(t, e, admin)
	_, _, err := e.Signin.JoinByLink(ctx, access.Client{}, access.LinkSignup{Token: in.link, Name: "Ada"})
	wantEnded(t, err, "this invite link is no longer valid", "joining by link")
	_, err = e.Accounts.CheckInvite(ctx, in.email)
	wantEnded(t, err, "this invite link is not valid any more", "looking at the emailed invite")
	wantEnded(t, e.Signin.InviteEmailLink(ctx, access.Client{Binding: "b"}, in.email), "this invite link is not valid any more", "asking for the sign-in email")
	_, err = e.Accounts.AcceptInvite(ctx, in.email, in.to, "Bo")
	wantEnded(t, err, "this invite link is not valid any more", "accepting the emailed invite")
	if n := accountCount(t, e, admin); n != before {
		t.Errorf("%d accounts, want %d", n, before)
	}
	in.listed(t, e, admin, true)
}

func (in sentInvites) listed(t *testing.T, e *testkit.Env, admin kernel.OwnerID, ended bool) {
	t.Helper()
	list, err := e.Accounts.Invites(ctx)
	must(t, err)
	found := 0
	for _, l := range list.Links {
		if l.InvitedBy == accountLabel(t, e, admin, in.id) {
			found++
			if l.Ended != ended {
				t.Errorf("link listed as ended: %v, want %v", l.Ended, ended)
			}
		}
	}
	for _, i := range list.Invites {
		if i.Email == in.to {
			found++
			if i.Ended != ended {
				t.Errorf("emailed invite listed as ended: %v, want %v", i.Ended, ended)
			}
		}
	}
	if found != 2 {
		t.Errorf("%d invitations listed, want 2: %+v", found, list)
	}
}

func accountLabel(t *testing.T, e *testkit.Env, admin, id kernel.OwnerID) string {
	t.Helper()
	list, err := e.Accounts.Accounts(ctx)
	must(t, err)
	for _, a := range list.Accounts {
		if a.ID == string(id) {
			return a.Name
		}
	}
	t.Fatalf("no account %s", id)
	return ""
}

func accountCount(t *testing.T, e *testkit.Env, admin kernel.OwnerID) int {
	t.Helper()
	list, err := e.Accounts.Accounts(ctx)
	must(t, err)
	return len(list.Accounts)
}

func wantEnded(t *testing.T, err error, sentence, what string) {
	t.Helper()
	wantKind(t, err, kernel.KindNotFound, what)
	if err != nil && !strings.Contains(err.Error(), sentence) {
		t.Errorf("%s says %q, want %q", what, err, sentence)
	}
}

// An invitation works while the admin who made it is one: suspended or made a
// member they stop, those of other admins don't, and an admin again has them back.
func TestInvitationsWorkWhileTheirSenderIsAnAdmin(t *testing.T) {
	for name, set := range map[string]func(e *testkit.Env, owner, id kernel.OwnerID, out bool) error{
		"suspended": func(e *testkit.Env, owner, id kernel.OwnerID, out bool) error {
			return e.Accounts.Suspend(ctx, owner, id, account.SuspendInput{Suspended: out})
		},
		"made a member": func(e *testkit.Env, owner, id kernel.OwnerID, out bool) error {
			role := account.RoleAdmin
			if out {
				role = account.RoleMember
			}
			return e.Accounts.SetRole(ctx, owner, id, role)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := testkit.New(t)
			owner, _ := e.Public(t)
			mai, alex := invitesOf(t, e, "mai"), invitesOf(t, e, "alex")
			must(t, set(e, owner, mai.id, true))
			mai.stopped(t, e, owner)
			alex.listed(t, e, owner, false)
			alex.used(t, e)

			must(t, set(e, owner, mai.id, false))
			mai.listed(t, e, owner, false)
			mai.used(t, e)
		})
	}
}

func (in sentInvites) used(t *testing.T, e *testkit.Env) {
	t.Helper()
	_, _, err := e.Signin.JoinByLink(ctx, access.Client{}, access.LinkSignup{Token: in.link, Name: "Ada"})
	must(t, err)
	_, err = e.Accounts.AcceptInvite(ctx, in.email, in.to, "Bo")
	must(t, err)
}

// Deleting the account ends its invitations for good.
func TestInvitationsEndWithTheirSendersAccount(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai := invitesOf(t, e, "mai")
	must(t, e.Accounts.DeleteMember(ctx, owner, mai.id, "mai@acme.dev"))
	_, _, err := e.Signin.JoinByLink(ctx, access.Client{}, access.LinkSignup{Token: mai.link, Name: "Ada"})
	wantEnded(t, err, "this invite link is no longer valid", "joining by link")
	_, err = e.Accounts.AcceptInvite(ctx, mai.email, mai.to, "Bo")
	wantEnded(t, err, "this invite link is not valid any more", "accepting the emailed invite")
}

// Whoever got the email can still stop invites to their address, and another
// admin can still cancel the invite or send a new one.
func TestAStoppedInvitationCanBeCancelledAndItsAddressStopped(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai := invitesOf(t, e, "mai")
	must(t, e.Accounts.Suspend(ctx, owner, mai.id, account.SuspendInput{Suspended: true}))
	list, err := e.Accounts.Invites(ctx)
	must(t, err)
	must(t, e.Accounts.RevokeInvite(ctx, owner, list.Invites[0].ID))
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: mai.to})
	must(t, err)
	must(t, e.Accounts.StopInvites(ctx, mai.email))
	if stopped, err := e.Accounts.InvitesStopped(ctx, mai.to); err != nil || !stopped {
		t.Errorf("stopped %v %v", stopped, err)
	}
}

// The email's "Stop all invites to this address" works after the sender's
// account is gone, also when the invitation was used or ran out.
func TestInvitesStopAfterTheirSendersAccountIsGone(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	mai := invitesOf(t, e, "mai")
	must(t, e.Accounts.DeleteMember(ctx, owner, mai.id, "mai@acme.dev"))
	_, err := e.Accounts.CheckInvite(ctx, mai.email)
	wantEnded(t, err, "this invite link is not valid any more", "looking at the invite")
	if list, err := e.Accounts.Invites(ctx); err != nil || len(list.Invites) != 0 {
		t.Errorf("open invites %+v, %v", list.Invites, err)
	}
	must(t, e.Accounts.StopInvites(ctx, mai.email))
	_, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: mai.to})
	wantKind(t, err, kernel.KindForbidden, "inviting the stopped address")
}

func TestInvitePageLeavesOutAnAddressLikeName(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	by, err := e.Accounts.Create(ctx, account.NewAccount{Email: "ana@example.org", Name: "Ana of acme.example", Role: account.RoleAdmin})
	must(t, err)
	out, err := e.Accounts.Invite(ctx, by.ID, account.InviteInput{Email: "new@example.org"})
	must(t, err)
	info, err := e.Accounts.CheckInvite(ctx, tokenOf(t, out.Link))
	must(t, err)
	if info.InvitedBy != by.Email {
		t.Errorf("invited by %q, want %q", info.InvitedBy, by.Email)
	}
}
