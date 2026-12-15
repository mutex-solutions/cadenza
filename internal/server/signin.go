package server

import (
	"context"
	"net/url"
	"time"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/adapter/oidc"
	"github.com/mutex-solutions/cadenza/internal/adapter/smtpmail"
	"github.com/mutex-solutions/cadenza/internal/adapter/webauthn"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// cleanStepsEvery is how often expired sign-in steps are deleted.
const cleanStepsEvery = time.Hour

// signin wires signing in with its adapters: passkeys for this server's
// public address, email over SMTP when configured, and OpenID Connect.
func (s *Server) signin(clock kernel.Clock) (*access.Signin, error) {
	u, err := url.Parse(s.cfg.PublicURL)
	if err != nil {
		return nil, err
	}
	deps := access.SigninDeps{Store: s.store.Access(), Clock: clock, Pub: s.bus,
		Mailer:  smtpmail.New(smtpmail.Config{Addr: s.cfg.SMTP.Addr, From: s.cfg.SMTP.From, User: s.cfg.SMTP.User, Password: s.cfg.SMTP.Password}),
		SSO:     oidc.New(oidc.Options{AllowHTTP: s.cfg.SSOAllowHTTP}),
		BaseURL: s.cfg.PublicURL, AllowHTTPIssuer: s.cfg.SSOAllowHTTP}
	// Passkeys need a domain name: a server reached by an IP address (Local
	// mode on a home network) runs without them.
	if pk, err := webauthn.New(webauthn.Config{RPID: u.Hostname(), RPName: "Cadenza", Origins: []string{s.cfg.PublicURL}}); err == nil {
		deps.Passkeys = pk
	} else {
		s.log.Info("passkeys are off: the public URL has no domain name", "public_url", s.cfg.PublicURL)
	}
	return access.NewSignin(deps), nil
}

// cleanSteps deletes expired sign-in steps every hour until ctx ends.
func (s *Server) cleanSteps(ctx context.Context, sg *access.Signin) {
	t := time.NewTicker(cleanStepsEvery)
	defer t.Stop()
	for {
		if _, err := sg.CleanSteps(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("deleting expired sign-in steps failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
