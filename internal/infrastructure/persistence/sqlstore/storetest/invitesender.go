package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// An invitation is used only while the account that made it is an admin who
// isn't suspended, also when that changed after the invitation was looked at.
// It can be cancelled either way.
func testInviteSender(t *testing.T, s Store) {
	r := s.Account()
	const mai, alex = kernel.OwnerID("o_mai"), kernel.OwnerID("o_alex")
	for _, id := range []kernel.OwnerID{mai, alex} {
		must(t, r.CreateAccount(ctx, &account.Account{ID: id, Email: string(id[2:]) + "@x.dev", Role: account.RoleAdmin, CreatedAt: t0}))
		must(t, r.CreateInviteLink(ctx, account.InviteLink{ID: "il_" + string(id), InvitedBy: string(id), People: 9,
			ExpiresAt: t0.Add(time.Hour).UnixMilli()}, "link of "+string(id), t0))
		must(t, r.CreateInvite(ctx, &account.Invite{ID: "iv_" + string(id), TokenHash: "mail of " + string(id), Email: "for-" + string(id) + "@x.dev",
			Role: account.RoleMember, InvitedBy: id, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
	}
	works := func(what string, id kernel.OwnerID, want bool) {
		t.Helper()
		member := kernel.OwnerID(kernel.NewID("o"))
		must(t, r.CreateAccount(ctx, &account.Account{ID: member, Role: account.RoleMember, CreatedAt: t0}))
		for call, err := range map[string]error{
			"look at the link": r.CheckInviteLink(ctx, "link of "+string(id), t0),
			"use the link":     s.Access().UseInviteLink(ctx, "link of "+string(id), member, t0),
		} {
			if want && err != nil || !want && !kernel.Is(err, kernel.KindNotFound) {
				t.Errorf("%s, %s of %s: %v, want it to work: %v", what, call, id, err, want)
			}
		}
		if inv, err := r.GetInviteByToken(ctx, "mail of "+string(id)); err != nil || inv.Usable(t0) != want {
			t.Errorf("%s, the emailed invite of %s: %+v %v, want it to work: %v", what, id, inv, err, want)
		}
	}
	refused := func(what string) {
		t.Helper()
		works(what, mai, false)
		works(what, alex, true)
		if ok, err := r.AcceptInvite(ctx, "iv_o_mai", "o_new", t0); err != nil || ok {
			t.Errorf("%s: accepted %v %v", what, ok, err)
		}
	}
	works("at first", mai, true)

	at := t0
	_, err := r.SetSuspended(ctx, mai, &at)
	must(t, err)
	refused("suspended")
	_, err = r.SetSuspended(ctx, mai, nil)
	must(t, err)
	works("enabled again", mai, true)

	_, err = r.SetRole(ctx, mai, account.RoleMember)
	must(t, err)
	refused("a member")
	if ok, err := r.CloseInvite(ctx, "iv_o_mai", t0); err != nil || !ok {
		t.Errorf("a member's invite is not cancelled: %v %v", ok, err)
	}
	if ok, err := r.AcceptInvite(ctx, "iv_o_alex", "o_new", t0); err != nil || !ok {
		t.Errorf("an admin's invite is not accepted: %v %v", ok, err)
	}
}
