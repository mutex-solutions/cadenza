package access

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// newStep stores a step and returns the secret that names it. data is
// stored as JSON. A binding ties it to the browser that started it.
func (s *Signin) newStep(ctx context.Context, kind string, account kernel.OwnerID, binding string, data any, ttl time.Duration) (string, error) {
	return s.addStep(ctx, s.d.Store, kind, account, binding, data, ttl)
}

// addStep stores a step through r, so a transaction can create it with the
// change it belongs to.
func (s *Signin) addStep(ctx context.Context, r Repo, kind string, account kernel.OwnerID, binding string, data any, ttl time.Duration) (string, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", kernel.Internal(err, "encode sign-in step")
	}
	secret := kernel.NewSecret("")
	now := s.d.Clock.Now()
	st := &Step{IDHash: kernel.HashSecret(secret), Kind: kind, Account: account, BindingHash: bindingHash(binding),
		Data: raw, CreatedAt: now, ExpiresAt: now.Add(ttl)}
	return secret, r.CreateStep(ctx, st)
}

// takeStep uses up a step: it must exist, be of this kind, not have expired
// and, if it was bound to a browser, be finished in that browser. into
// receives its data.
func (s *Signin) takeStep(ctx context.Context, r Repo, kind, secret, binding string, into any) (*Step, error) {
	st, err := r.TakeStep(ctx, kind, kernel.HashSecret(secret))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("this sign-in was already used or never started").WithFix("start signing in again")
	}
	if err != nil {
		return nil, err
	}
	if !s.d.Clock.Now().Before(st.ExpiresAt) {
		return nil, kernel.Unauthorized("this sign-in expired").WithFix("start signing in again")
	}
	if st.BindingHash != "" && !kernel.SecretEqual(st.BindingHash, bindingHash(binding)) {
		return nil, kernel.Unauthorized("this sign-in was started in another browser").
			WithFix("open the link in the browser where you asked for it")
	}
	if into != nil {
		if err := json.Unmarshal(st.Data, into); err != nil {
			return nil, kernel.Internal(err, "read sign-in step")
		}
	}
	return st, nil
}

// bindingHash is the stored form of a browser's sign-in cookie; "" for none.
func bindingHash(binding string) string {
	if binding == "" {
		return ""
	}
	return kernel.HashSecret(binding)
}

// CleanSteps deletes expired sign-in steps; the server runs it now and then.
func (s *Signin) CleanSteps(ctx context.Context) (int, error) {
	return s.d.Store.DeleteExpiredSteps(ctx, s.d.Clock.Now())
}
