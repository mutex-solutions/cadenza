package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Of the invites a deleted account sent only the address and the token stay,
// for the stop link, and those until the account with the address goes too.
func testInviteStopLink(t *testing.T, s Store) {
	r := s.Account()
	const mai, bo = kernel.OwnerID("o_mai"), kernel.OwnerID("o_bo")
	for _, id := range []kernel.OwnerID{mai, bo} {
		must(t, r.CreateAccount(ctx, &account.Account{ID: id, Email: string(id[2:]) + "@x.dev", Role: account.RoleAdmin, CreatedAt: t0}))
	}
	for token, i := range map[string]account.Invite{
		"open": {Email: "chi@x.dev", InvitedBy: mai}, "used": {Email: "bo@x.dev", InvitedBy: mai}, "own": {Email: "mai@x.dev", InvitedBy: mai},
		"other": {Email: "chi@x.dev", InvitedBy: bo},
	} {
		i.ID, i.TokenHash, i.Role, i.CreatedAt, i.ExpiresAt = "iv_"+token, token, account.RoleAdmin, t0, t0.Add(time.Hour)
		must(t, r.CreateInvite(ctx, &i))
	}
	if ok, err := r.AcceptInvite(ctx, "iv_used", bo, t0); err != nil || !ok {
		t.Fatalf("accept: %v %v", ok, err)
	}
	remove := func(id kernel.OwnerID) {
		t.Helper()
		_, err := s.Archive().DeleteAccount(ctx, account.Deletion{Owner: id, Email: string(id[2:]) + "@x.dev", Role: account.RoleAdmin, Actor: id,
			Log: account.Action{ID: kernel.NewID("al"), At: t0}})
		must(t, err)
	}
	keeps := func(token, email string) {
		t.Helper()
		got, err := r.GetInviteByToken(ctx, token)
		must(t, err)
		if got.ClosedAt == nil || !got.ClosedAt.Equal(got.CreatedAt) || got.Usable(t0) {
			t.Errorf("%s is closed at %v", token, got.ClosedAt)
		}
		got.ClosedAt = nil
		zero := kernel.FromMillis(0)
		if want := (account.Invite{ID: token, TokenHash: token, Email: email, Role: account.RoleMember, CreatedAt: zero, ExpiresAt: zero, SenderOut: true}); *got != want {
			t.Errorf("%s keeps %+v, want %+v", token, *got, want)
		}
	}
	remove(mai)
	keeps("open", "chi@x.dev")
	keeps("used", "bo@x.dev")
	_, err := r.GetInviteByToken(ctx, "own")
	wantNotFound(t, err)
	if list, err := r.OpenInvites(ctx, t0); err != nil || len(list) != 1 || list[0].ID != "iv_other" {
		t.Errorf("open invites %+v, %v; want the other admin's", list, err)
	}
	remove(bo)
	_, err = r.GetInviteByToken(ctx, "used")
	wantNotFound(t, err)
	keeps("open", "chi@x.dev")
	keeps("other", "chi@x.dev")
}
