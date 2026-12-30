package postgres

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// While the owner waits for their own account, an admin can still promote
// a member whose id comes after the owner's. The owner then sees the new admin.
func TestRoleChangesLockTheLowerAccountFirst(t *testing.T) {
	at := time.UnixMilli(1_800_000_000_000)
	s, svc := openHandled(t, at, account.RoleAdmin)
	ctx := t.Context()
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: "o_zoe", Role: account.RoleMember, CreatedAt: at}))
	owner, admin := make(chan error, 1), make(chan error, 1)
	must(t, s.Account().InTx(ctx, func(r account.Repo) error {
		if err := r.LockOwner(ctx, "o_owner"); err != nil {
			return err
		}
		go func() { owner <- svc.SetRole(ctx, "o_owner", "o_zoe", account.RoleMember) }()
		if !waitsOrEnds(ctx, t, s, owner) {
			t.Error("the owner did not wait for their account")
		}
		go func() { admin <- svc.SetRole(ctx, "o_ada", "o_zoe", account.RoleAdmin) }()
		if alsoWaitsOrEnds(ctx, t, s, 1, admin) {
			t.Error("the waiting owner already locked the member")
		}
		return nil
	}))
	must(t, <-admin)
	must(t, <-owner)
	got, err := s.Account().GetAccount(ctx, "o_zoe")
	must(t, err)
	if got.Role != account.RoleMember {
		t.Errorf("final role = %s, want member", got.Role)
	}
}
