package access

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// authDevice resolves a browser's session token or an app's access token.
// The device's last use is written at most once a minute.
func (s *Service) authDevice(ctx context.Context, token string) (*Principal, error) {
	d, err := s.store.GetSigninDeviceByToken(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) && strings.HasPrefix(token, PrefixWebSession) {
		// A device approved in Local mode signs in with a web session.
		return s.authWeb(ctx, token)
	}
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("signed out").WithFix("sign in again")
	}
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	if err := d.Check(now); err != nil {
		return nil, err
	}
	if err := s.checkGate(d.Account); err != nil {
		return nil, err
	}
	if now.Sub(d.LastUsedAt) >= touchEvery {
		if err := s.store.TouchSigninDevice(ctx, d.ID, now); err != nil {
			return nil, err
		}
	}
	return &Principal{Role: RoleOwner, Owner: d.Account, DeviceID: d.ID, Method: d.Method}, nil
}
