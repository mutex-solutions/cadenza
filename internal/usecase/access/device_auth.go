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
	// The account is checked before anything is written: a disabled or
	// deleted account's session must not be renewed.
	p, err := s.person(ctx, d.Account)
	if err != nil {
		return nil, err
	}
	renewed := false
	if !checkOnly(ctx) {
		if renewed, err = s.renewOrTouch(ctx, d, now); err != nil {
			return nil, err
		}
	}
	p.DeviceID, p.Method, p.ClientName = d.ID, d.Method, d.Name
	p.OwnSignIn = d.ApprovedBy == "" && d.Parent == ""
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
		moved, err := s.store.RenewSigninDevice(ctx, DeviceRenewal{ID: d.ID, TokenHash: d.TokenHash,
			TokenExpiresAt: until, ExpiresAt: until, At: now})
		if err == nil && !moved {
			// The device ended between reading and renewing it: signed out.
			return false, kernel.Unauthorized("signed out").WithFix("sign in again")
		}
		return moved, err
	}
	if now.Sub(d.LastUsedAt) >= accessdomain.TouchEvery {
		return false, s.store.TouchSigninDevice(ctx, d.ID, now)
	}
	return false, nil
}

// checkOnlyKey marks a context whose authentication must not count as use.
type checkOnlyKey struct{}

func checkOnly(ctx context.Context) bool { v, _ := ctx.Value(checkOnlyKey{}).(bool); return v }

// StillSignedIn checks that token still signs a person in without counting
// it as use: an open event stream asks every few seconds, which must not
// renew a browser nobody is using.
func (s *Service) StillSignedIn(ctx context.Context, token string) error {
	_, err := s.Authenticate(context.WithValue(ctx, checkOnlyKey{}, true), token)
	return err
}
