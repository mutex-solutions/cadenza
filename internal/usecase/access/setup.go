package access

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// OwnerAlreadySet is the Conflict error when an owner exists already.
func OwnerAlreadySet() error {
	return kernel.Conflict("this server is set up already").
		WithFix("sign in, or reset the owner password with `cadenza-server owner reset-password`")
}

// Setup creates the owner with a password. It fails once an owner exists, so
// it is only usable on a fresh server. Its transaction inserts the singleton
// owner before the account, so concurrent setups cannot both win.
func (s *Service) Setup(ctx context.Context, password string) error {
	if err := CheckPasswordRules(password); err != nil {
		return err
	}
	return s.createOwner(ctx, HashPassword(password), "")
}

// newOwnerRecord is the owner row: made by email setup when it has an
// address and no password.
func newOwnerRecord(hash, email string, at time.Time) *accessdomain.Owner {
	return &accessdomain.Owner{ID: accessdomain.SingletonOwnerID, PasswordHash: hash, CreatedAt: at, EmailSetup: hash == "" && email != ""}
}

// SetupOwner creates the owner of a server set up by email, with the
// verified address an emailed setup link proved (Signin.TakeSetupEmail) and
// no password: it signs in with a link to that address, or a passkey once it
// adds one. Like Setup, it fails once an owner exists.
func (s *Service) SetupOwner(ctx context.Context, email string) error {
	if email == "" {
		return kernel.Invalid("a passwordless owner needs a verified email address")
	}
	return s.createOwner(ctx, "", email)
}

// createOwner makes the owner on a fresh server; hash is "" for none.
func (s *Service) createOwner(ctx context.Context, hash, email string) error {
	return s.store.InTx(ctx, func(r Repo) error {
		if _, err := r.GetOwner(ctx); err == nil {
			return OwnerAlreadySet()
		} else if !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		return s.newOwner(ctx, r, hash, email)
	})
}

// newOwner makes the first account: the owner, with its password hash ("" for
// none), and its account
// with the owner role (package account reads it). The singleton owner id is
// the primary key, so a concurrent insert fails with a Conflict and rolls
// back this transaction, account included.
func (s *Service) newOwner(ctx context.Context, r Repo, hash, email string) error {
	now := s.clock.Now()
	o := newOwnerRecord(hash, email, now)
	if err := r.CreateOwner(ctx, o); err != nil {
		return err
	}
	return r.CreateSigninAccount(ctx, &Account{ID: o.ID, Email: email, Role: AccountOwner, CreatedAt: now})
}
