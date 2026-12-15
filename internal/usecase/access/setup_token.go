package access

import (
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// PrefixSetup marks the one-time token that proves the person setting a
// new server up can read its log.
const PrefixSetup = "cz_setup_"

// NewSetupToken makes the token first-run setup needs from anywhere but the
// server's own computer; the server prints it in its log at start. Without
// one, setup works only there.
func (s *Service) NewSetupToken() string {
	token := kernel.NewSecret(PrefixSetup)
	s.setupHash = kernel.HashSecret(token)
	return token
}

// CheckSetup lets first-run setup through from the server's own computer,
// or with the setup token, so the first caller on the network can't claim
// an unconfigured server.
func (s *Service) CheckSetup(token string, loopback bool) error {
	if loopback || (s.setupHash != "" && token != "" && kernel.SecretEqual(s.setupHash, kernel.HashSecret(token))) {
		return nil
	}
	return kernel.Forbidden("setting up this server needs its setup token").
		WithFix("copy the setup token from the server's log (it starts with %s), or open the app on the server's own computer", PrefixSetup)
}
