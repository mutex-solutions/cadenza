package access

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// SignedIn reports whether the sign-in ref names (Principal.SignIn) still
// holds. A device must itself be signed in. For an app, signing out or
// removing its browser ends access, but browser expiry alone does not.
// A Local web session must still be valid. "" holds.
func (s *Service) SignedIn(ctx context.Context, ref string) (bool, error) {
	return signInHolds(ctx, s.store, ref, s.clock.Now())
}

func signInHolds(ctx context.Context, r parentReader, ref string, now time.Time) (bool, error) {
	return alive(CheckSignIn(ctx, r, ref, now))
}

// CheckSignIn refuses a sign-in that SignedIn says no to, in the words its next
// call would hear. In a transaction with the account's lock the answer stays
// true until it ends.
func CheckSignIn(ctx context.Context, r parentReader, ref string, now time.Time) error {
	if ref == "" {
		return nil
	}
	if strings.HasPrefix(ref, accessdomain.ParentWebSession) {
		err := parentSignedIn(ctx, r, &accessdomain.Device{Parent: ref}, now)
		if kernel.Is(err, kernel.KindUnauthorized) {
			return errSignedOut()
		}
		return err
	}
	d, err := r.GetSigninDevice(ctx, ref)
	if kernel.Is(err, kernel.KindNotFound) {
		return errSignedOut()
	}
	if err != nil {
		return err
	}
	if !d.SignedIn(now) {
		return d.Check(now)
	}
	return parentSignedIn(ctx, r, d, now)
}

func errSignedOut() error { return kernel.Unauthorized("signed out").WithFix("sign in again") }

// alive turns a sign-in check's refusal into false.
func alive(err error) (bool, error) {
	if kernel.Is(err, kernel.KindUnauthorized) {
		return false, nil
	}
	return err == nil, err
}

// readOnce asks for each sign-in once, for checks that follow each other under
// one lock.
type readOnce struct {
	parentReader
	seen map[string]*accessdomain.Device
}

func (o *readOnce) GetSigninDevice(ctx context.Context, id string) (*accessdomain.Device, error) {
	if d := o.seen[id]; d != nil {
		return d, nil
	}
	d, err := o.parentReader.GetSigninDevice(ctx, id)
	if err != nil {
		return nil, err
	}
	if o.seen == nil {
		o.seen = map[string]*accessdomain.Device{}
	}
	o.seen[id] = d
	return d, nil
}
