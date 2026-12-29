package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// The admins' log keeps what was done, says whether somebody did a thing
// since a moment, and is read newest first.
func testAdminLog(t *testing.T, r account.Repo, owner kernel.OwnerID) {
	t.Helper()
	must(t, r.AddAction(ctx, &account.Action{ID: "al_1", At: t0, Actor: owner, Action: "role", Target: "o_2", Detail: "admin"}))
	must(t, r.AddAction(ctx, &account.Action{ID: "al_2", At: t0.Add(time.Second), Actor: owner, Action: "mode", Detail: "public"}))
	for _, c := range []struct {
		action, target string
		since          time.Time
		want           bool
	}{
		{"role", "o_2", t0.Add(-time.Millisecond), true}, {"role", "o_2", t0, false}, {"role", "o_3", t0.Add(-time.Hour), false}, {"mode", "o_2", t0.Add(-time.Hour), false},
	} {
		if got, err := r.ActedSince(ctx, owner, c.action, c.target, c.since); err != nil || got != c.want {
			t.Errorf("%s of %s since %s: %v, %v", c.action, c.target, c.since, got, err)
		}
	}
	acts, err := r.ListActions(ctx, nil, 200)
	must(t, err)
	if len(acts) != 2 || acts[0].ID != "al_2" {
		t.Fatalf("log = %+v (newest first)", acts)
	}
	testAdminLogPages(t, r)
}

// A page ends where the next begins, also between entries of one moment, and
// an entry comes with the accounts and the invite it names, while they exist.
func testAdminLogPages(t *testing.T, r account.Repo) {
	t.Helper()
	const admin = kernel.OwnerID("o_log")
	must(t, r.CreateAccount(ctx, &account.Account{ID: admin, Email: "admin@example.com", Name: "Ana", Role: account.RoleAdmin, CreatedAt: t0}))
	at := t0.Add(time.Hour)
	must(t, r.CreateInvite(ctx, &account.Invite{ID: "iv_log", TokenHash: "h_log", Email: "log@example.com", Role: account.RoleMember, InvitedBy: admin,
		CreatedAt: at, ExpiresAt: at.Add(time.Hour)}))
	must(t, r.AddAction(ctx, &account.Action{ID: "al_4", At: at, Actor: admin, Action: "invite-revoke", Target: "iv_log"}))
	must(t, r.AddAction(ctx, &account.Action{ID: "al_3", At: at, Actor: "o_gone", Action: "suspend", Target: string(admin)}))
	must(t, r.AddAction(ctx, &account.Action{ID: "al_5", At: at, Actor: admin, Action: "delete", Target: "o_gone"}))
	var got []account.Action
	var before *account.ActionCursor
	for range 5 {
		page, err := r.ListActions(ctx, before, 1)
		must(t, err)
		if len(page) != 1 {
			t.Fatalf("a page of one has %d entries", len(page))
		}
		got = append(got, page[0])
		before = &account.ActionCursor{At: kernel.Millis(page[0].At), ID: page[0].ID}
	}
	if last, err := r.ListActions(ctx, before, 1); err != nil || len(last) != 0 {
		t.Fatalf("after the oldest entry: %+v, %v", last, err)
	}
	for i, id := range []string{"al_5", "al_4", "al_3", "al_2", "al_1"} {
		if got[i].ID != id {
			t.Errorf("entry %d is %s, want %s", i, got[i].ID, id)
		}
	}
	wantNamed(t, got[0], got[1], got[2], admin)
}

// wantNamed checks what a deletion and a revoked invite by admin, and a
// suspension of admin by a deleted account, come with.
func wantNamed(t *testing.T, deletion, revoked, suspension account.Action, admin kernel.OwnerID) {
	t.Helper()
	if a := deletion; a.By == nil || a.By.ID != admin || a.By.Name != "Ana" || a.By.Email != "admin@example.com" || a.By.Role != account.RoleAdmin || a.About != nil {
		t.Errorf("a deletion by %+v of %+v", a.By, a.About)
	}
	if a := revoked; a.InviteEmail != "log@example.com" || a.About != nil {
		t.Errorf("a revoked invite: %+v", a)
	}
	if a := suspension; a.By != nil || a.About == nil || a.About.ID != admin || a.InviteEmail != "" {
		t.Errorf("a suspension by %+v of %+v", a.By, a.About)
	}
}
