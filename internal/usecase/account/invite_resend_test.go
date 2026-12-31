package account_test

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// A resent invite whose email fails is there: its link is in the answer and
// works, and the old one is over.
func TestAResentInviteWhoseEmailFailsHasItsLink(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	old, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "mai@acme.dev"})
	must(t, err)
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Mailer: brokenMailer{}, Clock: e.Clock,
		Config: account.Config{PublicURL: e.BaseURL}})
	svc.UseInviteSignIn(func(context.Context) (bool, error) { return true, nil })
	must(t, svc.Load(ctx))
	out, err := svc.Invite(ctx, owner, account.InviteInput{Email: "mai@acme.dev", Resends: old.ID})
	must(t, err)
	if out.Emailed || out.Link == "" {
		t.Fatalf("resent = %+v", out)
	}
	_, err = svc.CheckInvite(ctx, tokenOf(t, out.Link))
	must(t, err)
	_, err = svc.CheckInvite(ctx, tokenOf(t, old.Link))
	wantKind(t, err, kernel.KindNotFound, "the old link")
}

// Only the invite to the same address with the same role is resent, and both
// steps are in the admins' log. One that ran out while the list was open is
// resent too.
func TestResendIsForTheSameInvite(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	admin, _ := e.Member(t, "ada@acme.dev", account.RoleAdmin)
	boss, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "boss@acme.dev", Role: account.RoleAdmin})
	must(t, err)
	for what, in := range map[string]account.InviteInput{
		"another address": {Email: "other@acme.dev", Resends: boss.ID},
		"another role":    {Email: "boss@acme.dev", Resends: boss.ID},
		"no such invite":  {Email: "other@acme.dev", Resends: "iv_none"},
	} {
		_, err := e.Accounts.Invite(ctx, admin, in)
		wantKind(t, err, kernel.KindNotFound, what)
	}
	_, err = e.Accounts.CheckInvite(ctx, tokenOf(t, boss.Link))
	must(t, err)

	e.Clock.Advance(account.InviteTTL + time.Minute)
	again, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "Boss@acme.dev", Role: account.RoleAdmin, Resends: boss.ID})
	must(t, err)
	info, err := e.Accounts.CheckInvite(ctx, tokenOf(t, again.Link))
	must(t, err)
	if info.Email != "boss@acme.dev" || info.Role != account.RoleAdmin {
		t.Errorf("resent = %+v", info)
	}
	wantLine(t, adminLog(t, e), "invite-revoke", "Owner > boss@acme.dev | ")
	wantLine(t, adminLog(t, e), "invite", "Owner > boss@acme.dev | admin")
}

// The log, newest first, has the new invite above the end of the old one,
// though both happen at once.
func TestTheLogHasBothLinesOfAResendInOrder(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	last, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "mai@acme.dev"})
	must(t, err)
	for i := range 12 {
		e.Clock.Advance(25 * time.Hour) // past the day's limit
		last, err = e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "mai@acme.dev", Resends: last.ID})
		must(t, err)
		log, err := e.Accounts.AdminLog(ctx, account.AdminLogQuery{})
		must(t, err)
		if a, b := log.Items[0].Action, log.Items[1].Action; a != "invite" || b != "invite-revoke" {
			t.Fatalf("resend %d reads %s above %s", i+1, a, b)
		}
	}
}
