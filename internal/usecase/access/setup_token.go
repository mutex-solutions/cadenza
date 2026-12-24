package access

import (
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// PrefixSetup marks the one-time token that proves the person setting a
// new server up can read its log.
const PrefixSetup = "cz_setup_"

// NewSetupToken makes the token first-run setup needs from anywhere but a
// Local server's own computer; the server prints it in its log at start.
// Without one, setup works only there.
func (s *Service) NewSetupToken() string {
	token := kernel.NewSecret(PrefixSetup)
	hash := kernel.HashSecret(token)
	s.setupHash.Store(&hash)
	return token
}

// CheckSetup lets first-run setup through with the setup token, or without
// it from a Local server's own computer (ownComputer), so the first caller
// on the network can't claim an unconfigured server.
func (s *Service) CheckSetup(token string, ownComputer bool) error {
	if ownComputer {
		return nil
	}
	if hash := s.setupHash.Load(); hash != nil && token != "" {
		if kernel.SecretEqual(*hash, kernel.HashSecret(token)) {
			return nil
		}
		return kernel.Forbidden("that setup token is not the current one").
			WithFix("copy the latest setup token from the server's log")
	}
	return kernel.Forbidden("setting up this server needs its setup token").
		WithFix("copy the setup token from the server's log (it starts with %s), or in Local mode open the app on the server's own computer", PrefixSetup)
}

// EndSetup retires the setup token once setup made the owner: it works once.
func (s *Service) EndSetup() { s.setupHash.Store(nil) }
