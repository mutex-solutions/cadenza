package access

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// OwnerAlreadySet is the Conflict error when an owner exists already.
func OwnerAlreadySet() error {
	return kernel.Conflict("the owner password is already set").
		WithFix("log in, or reset it with `cadenza-server owner reset-password`")
}

// Setup creates the owner with a password. It fails once an owner exists, so
// it is only usable on a fresh server. Its transaction inserts the singleton
// owner before the account, so concurrent setups cannot both win.
func (s *Service) Setup(ctx context.Context, password string) error {
	return s.SetupOwner(ctx, password, "")
}

// SetupOwner is Setup with the owner's verified email address, which an
// emailed setup link proved (Signin.TakeSetupEmail); "" for none.
func (s *Service) SetupOwner(ctx context.Context, password, email string) error {
	if err := CheckPasswordRules(password); err != nil {
		return err
	}
	hash := HashPassword(password)
	return s.store.InTx(ctx, func(r Repo) error {
		if _, err := r.GetOwner(ctx); err == nil {
			return OwnerAlreadySet()
		} else if !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		return s.newOwner(ctx, r, hash, email)
	})
}

// newOwner makes the first account: the password owner and its account
// with the owner role (package account reads it). The singleton owner id is
// the primary key, so a concurrent insert fails with a Conflict and rolls
// back this transaction, account included.
func (s *Service) newOwner(ctx context.Context, r Repo, hash, email string) error {
	now := s.clock.Now()
	o := &accessdomain.Owner{ID: accessdomain.SingletonOwnerID, PasswordHash: hash, CreatedAt: now}
	if err := r.CreateOwner(ctx, o); err != nil {
		return err
	}
	return r.CreateSigninAccount(ctx, &Account{ID: o.ID, Email: email, Role: AccountOwner, CreatedAt: now})
}
