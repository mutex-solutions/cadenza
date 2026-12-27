package notify

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// SignIns says whether a sign-in a device registered from still holds
// (package access).
type SignIns interface {
	SignedIn(ctx context.Context, ref string) (bool, error)
}

// currentDevice is the owner's device as it is registered now, or nil when it
// may not get notifications. It may have changed since it was listed, so a
// send asks everything of this one row and goes out with it.
func (s *Service) currentDevice(ctx context.Context, owner kernel.OwnerID, id string) (*notifydomain.Device, error) {
	d, err := s.repo.GetDevice(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil || d.DisabledAt != nil {
		return nil, err
	}
	if live, err := s.stillSignedIn(ctx, d); err != nil || !live {
		return nil, err
	}
	return d, nil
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
