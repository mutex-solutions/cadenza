// Email proofs and the devices they authorize share a transaction.

package access

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

type emailFinish func(Repo, *eventlog.Batch, *Account, bool) error

// Wrong guesses commit their counters. A matching proof rolls back with
// any refusal, including a change of policy since the email went out.
func (s *Signin) redeemEmail(ctx context.Context, finish emailFinish, check func(Repo) (codeCheck, error)) (codeCheck, error) {
	var res codeCheck
	var join emailLinkData
	var err error
	for range 3 {
		err = s.emailTx(ctx, finish, func(r Repo, b *eventlog.Batch) error {
			var err error
			res, err = check(r)
			if err != nil || !res.right {
				return err
			}
			if finish == nil {
				if res.row.Email != s.d.OwnerEmail {
					return errNotOwnerEmail()
				}
				return nil
			}
			if res.row.Account == "" {
				return s.checkEmailJoin(ctx, r, res.row, &join)
			}
			return s.finishEmail(ctx, r, b, res.row, false, finish)
		})
		if !kernel.Is(err, kernel.KindConflict) {
			break
		}
	}
	res.spent = err == nil && res.right
	if !res.spent || finish == nil {
		return res, err
	}
	if res.row.Account != "" {
		s.proved(ctx, res.row.Account)
		return res, nil
	}
	// Account creation owns its own transaction. Only the winner of the
	// proof above can accept an invite, sign up or claim the server.
	acct, made, err := s.newEmailAccount(ctx, res.row.Email, join)
	if err != nil {
		return res, err
	}
	res.row.Account = acct.ID
	s.proved(ctx, acct.ID)
	err = s.inTx(ctx, func(r Repo, b *eventlog.Batch) error {
		return s.finishEmail(ctx, r, b, res.row, made, finish)
	})
	return res, err
}

// OnEmailProved sets what runs once somebody proved that their account's
// address is theirs, with a code or a link sent to it.
func (s *Signin) OnEmailProved(f func(ctx context.Context, id kernel.OwnerID)) { s.onEmailProved = f }

func (s *Signin) proved(ctx context.Context, id kernel.OwnerID) {
	if s.onEmailProved != nil {
		s.onEmailProved(ctx, id)
	}
}

// Setup proves only the address and has no device events to publish.
func (s *Signin) emailTx(ctx context.Context, finish emailFinish, fn func(Repo, *eventlog.Batch) error) error {
	if finish == nil {
		return s.d.Store.InTx(ctx, func(r Repo) error { return fn(r, nil) })
	}
	return s.inTx(ctx, fn)
}

func (s *Signin) finishEmail(ctx context.Context, r Repo, b *eventlog.Batch, row *EmailCode, made bool, finish emailFinish) error {
	acct, err := r.Account(ctx, row.Account)
	if err != nil {
		return err
	}
	if row.Email == "" || acct.Email != row.Email {
		return kernel.Forbidden("this email can't sign in")
	}
	if err := s.allowed(ctx, r, acct, MethodEmail); err != nil {
		return err
	}
	return finish(r, b, acct, made)
}

func (s *Signin) checkEmailJoin(ctx context.Context, r Repo, row *EmailCode, data *emailLinkData) error {
	if err := json.Unmarshal(row.Data, data); err != nil {
		return kernel.Internal(err, "read email code")
	}
	role := AccountMember
	switch {
	case data.ClaimOwner && s.ClaimByEmail() && row.Email == s.d.OwnerEmail:
		role = AccountOwner
	case data.SignUp && s.SignupOpen():
		// An account can appear between asking for the code and using it.
		acct, err := r.AccountByEmail(ctx, row.Email)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		if s.disabled(acct) {
			return kernel.Forbidden("this email can't sign in")
		}
	case data.InviteToken == "" || s.localMode():
		return kernel.Forbidden("this email can't sign in")
	}
	st, err := s.settings(ctx, r)
	if err != nil {
		return err
	}
	if !st.Allows(MethodEmail, role) {
		return kernel.Forbidden("this email can't sign in")
	}
	return nil
}
