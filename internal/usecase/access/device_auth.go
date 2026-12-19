package access

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// authDevice resolves a browser's session token or an app's access token.
// The device's last use is written at most once a minute; a browser in use
// renews its session (accessdomain.Device.Renewal).
func (s *Service) authDevice(ctx context.Context, token string) (*accessdomain.Principal, error) {
	d, err := s.store.GetSigninDeviceByToken(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) && strings.HasPrefix(token, accessdomain.PrefixWebSession) {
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
	if err := parentSignedIn(ctx, s.store, d, now); err != nil {
		return nil, err
	}
	renewed, err := s.renewOrTouch(ctx, d, now)
	if err != nil {
		return nil, err
	}
	p, err := s.person(ctx, d.Account)
	if err != nil {
		return nil, err
	}
	p.DeviceID, p.Method = d.ID, d.Method
	if renewed {
		p.CookieUntil = d.CookieUntil()
	}
	return p, nil
}

// renewOrTouch moves a browser's session end later when it is used past half
// its life (up to the hard limit), else writes its last use at most once a
// minute. It reports whether the session moved.
func (s *Service) renewOrTouch(ctx context.Context, d *accessdomain.Device, now time.Time) (bool, error) {
	if until, ok := d.Renewal(now); ok {
		return s.store.RenewSigninDevice(ctx, DeviceRenewal{ID: d.ID, TokenHash: d.TokenHash,
			TokenExpiresAt: until, ExpiresAt: until, At: now})
	}
	if now.Sub(d.LastUsedAt) >= accessdomain.TouchEvery {
		return false, s.store.TouchSigninDevice(ctx, d.ID, now)
	}
	return false, nil
}
