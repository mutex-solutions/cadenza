package notify

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
)

// SignIns says whether a sign-in a device registered from still holds
// (package access).
type SignIns interface {
	SignedIn(ctx context.Context, ref string) (bool, error)
}

// stillSignedIn reports whether d may still get notifications; a device
// whose sign-in ended (signed out, removed) is turned off, so nothing about
// the account reaches it after sign-out.
func (s *Service) stillSignedIn(ctx context.Context, d *notifydomain.Device) (bool, error) {
	if s.signIns == nil || d.SignIn == "" {
		return true, nil
	}
	live, err := s.signIns.SignedIn(ctx, d.SignIn)
	if err != nil || live {
		return live, err
	}
	return false, s.repo.DisableSignInDevice(ctx, d.Owner, d.ID, d.SignIn, s.clock.Now())
}
