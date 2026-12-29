package store

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// CheckAccount reads the committed state after LockOwner, which deletion and
// suspension also take. The in-memory suspension list can still be catching up.
func (r *repo) CheckAccount(ctx context.Context, owner kernel.OwnerID) error {
	a, err := r.GetAccount(ctx, owner)
	if kernel.Is(err, kernel.KindNotFound) {
		// A new server's owner has no account until they first use it.
		waiting, err := r.OwnersWithoutAccount(ctx)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(waiting, func(a account.Account) bool { return a.ID == owner }) {
			return nil
		}
		return kernel.Unauthorized("this account no longer exists").WithFix("sign in again")
	}
	if err != nil {
		return wrap(err, "look for the account")
	}
	if a.Suspended() {
		return kernel.Forbidden("this account is suspended").WithFix("ask the server's admins")
	}
	return nil
}
