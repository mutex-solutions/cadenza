package storetest

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// resending is a server with two admins, each with limit invites a day.
func resending(t *testing.T, s Store, over account.Store, limit int) *account.Service {
	t.Helper()
	svc := account.NewService(account.Deps{Store: over, Settings: s.Settings(), Mailer: noMail{}, Clock: kernel.NewFakeClock(t0),
		Config: account.Config{ModeEnv: account.ModePublic, PublicURL: "https://cadenza.test", InvitesPerDay: limit}})
	svc.UseInviteSignIn(func(context.Context) (bool, error) { return true, nil })
	for id, role := range map[kernel.OwnerID]string{chief: account.RoleOwner, admin: account.RoleAdmin} {
		if _, err := s.Account().GetAccount(ctx, id); err != nil {
			must(t, s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: string(id[2:]) + "@example.com", Role: role, CreatedAt: t0}))
		}
	}
	return svc
}

func inviteToken(out account.InviteOutput) string {
	_, token, _ := strings.Cut(out.Link, account.InvitePath)
	return token
}

// openTo are the ids of the open invites to an address.
func openTo(t *testing.T, s Store, email string) []string {
	t.Helper()
	open, err := s.Account().OpenInvites(ctx, t0)
	must(t, err)
	var ids []string
	for i := range open {
		if open[i].Email == email {
			ids = append(ids, open[i].ID)
		}
	}
	return ids
}

// Resending an invite makes the new one and ends the old one, or changes
// nothing: at the day's limit, and when somebody was faster.
func testInviteResend(t *testing.T, s Store) {
	t.Run("limit", func(t *testing.T) { testResendLimit(t, s) })
	t.Run("two admins", func(t *testing.T) { testResendTwoAdmins(t, s) })
	t.Run("accepted first", func(t *testing.T) { testResendAccepted(t, s) })
	t.Run("accepted meanwhile", func(t *testing.T) { testResendWhileAccepted(t, s) })
}

func testResendLimit(t *testing.T, s Store) {
	svc := resending(t, s, s.Account(), 2)
	in := account.InviteInput{Email: "limit@acme.dev"}
	first, err := svc.Invite(ctx, chief, in)
	must(t, err)
	in.Resends = first.ID
	second, err := svc.Invite(ctx, chief, in) // one below the limit
	if err != nil {
		t.Fatalf("resending below the limit: %v", err)
	}
	if _, err := svc.CheckInvite(ctx, inviteToken(first)); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("the old link after resending: %v", err)
	}
	in.Resends = second.ID
	_, err = svc.Invite(ctx, chief, in) // at the limit
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "you sent 2 invites today, the most for one day") {
		t.Errorf("resending at the limit: %v", err)
	}
	if _, err := svc.CheckInvite(ctx, inviteToken(second)); err != nil {
		t.Errorf("the link after a refused resend: %v", err)
	}
	if open := openTo(t, s, in.Email); len(open) != 1 || open[0] != second.ID {
		t.Errorf("open invites %v, want only %s", open, second.ID)
	}
}

func testResendTwoAdmins(t *testing.T, s Store) {
	svc := resending(t, s, s.Account(), 1000)
	for round := range 8 {
		in := account.InviteInput{Email: fmt.Sprintf("two%d@acme.dev", round)}
		old, err := svc.Invite(ctx, chief, in)
		must(t, err)
		in.Resends = old.ID
		var outs [2]account.InviteOutput
		var errs [2]error
		atOnce(func() { outs[0], errs[0] = svc.Invite(ctx, chief, in) }, func() { outs[1], errs[1] = svc.Invite(ctx, admin, in) })
		won := 0
		if errs[0] != nil {
			won = 1
		}
		if lost := errs[1-won]; errs[won] != nil || !kernel.Is(lost, kernel.KindNotFound) && !kernel.Is(lost, kernel.KindConflict) {
			t.Fatalf("two admins resending at once: %v and %v, want one new invite and one refusal", errs[0], errs[1])
		}
		if open := openTo(t, s, in.Email); len(open) != 1 || open[0] != outs[won].ID {
			t.Fatalf("open invites %v, want only %s", open, outs[won].ID)
		}
		_, err = svc.CheckInvite(ctx, inviteToken(outs[won]))
		must(t, err)
	}
}

// The invite is accepted right before the resend is stored.
func testResendAccepted(t *testing.T, s Store) {
	held := &adminStore{Store: s.Account()}
	svc := resending(t, s, held, 1000)
	in := account.InviteInput{Email: "joined@acme.dev"}
	old, err := svc.Invite(ctx, chief, in)
	must(t, err)
	other := resending(t, s, s.Account(), 1000)
	held.before = func() {
		_, err := other.AcceptInvite(ctx, inviteToken(old), in.Email, "Mai")
		must(t, err)
	}
	in.Resends = old.ID
	if _, err := svc.Invite(ctx, chief, in); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "already has an account") {
		t.Errorf("resending an invite accepted just now: %v", err)
	}
	if open := openTo(t, s, in.Email); len(open) != 0 {
		t.Errorf("open invites %v after it was accepted", open)
	}
}

func testResendWhileAccepted(t *testing.T, s Store) {
	svc := resending(t, s, s.Account(), 1000)
	for round := range 8 {
		in := account.InviteInput{Email: fmt.Sprintf("while%d@acme.dev", round)}
		old, err := svc.Invite(ctx, chief, in)
		must(t, err)
		in.Resends = old.ID
		var joined, resent error
		atOnce(func() { _, joined = svc.AcceptInvite(ctx, inviteToken(old), in.Email, "Mai") },
			func() { _, resent = svc.Invite(ctx, []kernel.OwnerID{chief, admin}[round%2], in) })
		if (joined == nil) == (resent == nil) {
			t.Fatalf("accepted: %v, resent: %v; want exactly one of them", joined, resent)
		}
		want := 0
		if resent == nil {
			want = 1
		}
		if open := openTo(t, s, in.Email); len(open) != want {
			t.Fatalf("%d open invites (accepted: %v, resent: %v), want %d", len(open), joined, resent, want)
		}
	}
}

// atOnce starts both at the same moment and waits for them.
func atOnce(calls ...func()) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, call := range calls {
		wg.Go(func() { <-start; call() })
	}
	close(start)
	wg.Wait()
}
