package access

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// SignedIn reports whether the sign-in ref names (Principal.SignIn) still
// holds: a device not signed out, expired or handed from one that was, or
// a Local-mode web session that still exists. "" holds.
func (s *Service) SignedIn(ctx context.Context, ref string) (bool, error) {
	if ref == "" {
		return true, nil
	}
	now := s.clock.Now()
	if strings.HasPrefix(ref, accessdomain.ParentWebSession) {
		return alive(parentSignedIn(ctx, s.store, &accessdomain.Device{Parent: ref}, now))
	}
	d, err := s.store.GetSigninDevice(ctx, ref)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	if err != nil || !d.SignedIn(now) {
		return false, err
	}
	return alive(parentSignedIn(ctx, s.store, d, now))
}

// alive turns a sign-in check's refusal into false.
func alive(err error) (bool, error) {
	if kernel.Is(err, kernel.KindUnauthorized) {
		return false, nil
	}
	return err == nil, err
}
