package access

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// makeStep builds a step and its secret. data is stored as JSON. A binding
// ties it to the browser that started it.
func (s *Signin) makeStep(kind string, account kernel.OwnerID, binding string, data any, ttl time.Duration) (string, *Step, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", nil, kernel.Internal(err, "encode sign-in step")
	}
	secret := kernel.NewSecret("")
	now := s.d.Clock.Now()
	st := &Step{IDHash: kernel.HashSecret(secret), Kind: kind, Account: account, BindingHash: bindingHash(binding),
		Data: raw, CreatedAt: now, ExpiresAt: now.Add(ttl)}
	return secret, st, nil
}

// newStep stores a step and returns the secret that names it.
func (s *Signin) newStep(ctx context.Context, kind string, account kernel.OwnerID, binding string, data any, ttl time.Duration) (string, error) {
	secret, st, err := s.makeStep(kind, account, binding, data, ttl)
	if err != nil {
		return "", err
	}
	return secret, s.d.Store.CreateStep(ctx, st)
}

// takeStep uses up a step: it must exist, be of this kind, not have expired
// and, if it was bound to a browser, be finished in that browser. into
// receives its data.
func (s *Signin) takeStep(ctx context.Context, r Repo, kind, secret, binding string, into any) (*Step, error) {
	st, err := r.TakeStep(ctx, kind, kernel.HashSecret(secret))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("this sign-in was already used or never started").WithFix("start signing in again").
			WithReason(kernel.ReasonSigninUsed)
	}
	if err != nil {
		return nil, err
	}
	if !s.d.Clock.Now().Before(st.ExpiresAt) {
		return nil, kernel.Unauthorized("this sign-in expired").WithFix("start signing in again").WithReason(kernel.ReasonSigninExpired)
	}
	if st.BindingHash != "" && !kernel.SecretEqual(st.BindingHash, bindingHash(binding)) {
		return nil, kernel.Unauthorized("this sign-in was started in another browser").
			WithFix("open the link in the browser where you asked for it").WithReason(kernel.ReasonSigninElsewhere)
	}
	if into != nil {
		if err := json.Unmarshal(st.Data, into); err != nil {
			return nil, kernel.Internal(err, "read sign-in step")
		}
	}
	return st, nil
}

func signinStepError(err error) error {
	if kernel.Is(err, kernel.KindForbidden) || kernel.Is(err, kernel.KindUnauthorized) || kernel.Is(err, kernel.KindNotFound) {
		return errSigninStep()
	}
	return err
}

func errSigninStep() error {
	return kernel.Unauthorized("this sign-in didn't work").WithFix("start signing in again")
}

// bindingHash is the stored form of a browser's sign-in cookie; "" for none.
func bindingHash(binding string) string {
	if binding == "" {
		return ""
	}
	return kernel.HashSecret(binding)
}

// pairingKept is how long a pairing outlives its code, so that a computer
// still asking hears that the code expired.
const pairingKept = time.Hour

// uncollectedKept is how long an approved pairing waits for its computer, which
// asks every few seconds while `cadenza login` runs.
const uncollectedKept = 24 * time.Hour

// CleanSteps deletes expired sign-in steps, email codes that expired or
// ended, email guards with nothing left to remember, and the security log
// lines written for addresses with no account, and old pairings; the server
// runs it now and then. The steps are separate statements on purpose: each is idempotent,
// and one failing leaves the others for the next run.
func (s *Signin) CleanSteps(ctx context.Context) (int, error) {
	now := s.d.Clock.Now()
	total := 0
	for _, clean := range []func() (int, error){
		func() (int, error) { return s.d.Store.DeleteExpiredSteps(ctx, now) },
		func() (int, error) { return s.d.Store.DeleteOldEmailCodes(ctx, now) },
		func() (int, error) {
			return s.d.Store.DeleteQuietEmailCodeGuards(ctx, now, now.Add(-attemptWindow), now.Add(-emailFailureMemory), now.Add(-emailLockoutMemory))
		},
		func() (int, error) { return s.d.Store.DeleteUnownedSecurityLog(ctx) },
		func() (int, error) {
			return s.d.Store.DeleteOldPairings(ctx, now.Add(-pairingKept), now.Add(-uncollectedKept))
		},
	} {
		n, err := clean()
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
