package server

import (
	"context"
	"net/url"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/oidc"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/webauthn"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// cleanStepsEvery is how often expired sign-in steps are deleted.
const cleanStepsEvery = time.Hour

// signin wires signing in with its adapters: passkeys for this server's
// public address, email over SMTP when configured, and OpenID Connect.
func (s *Server) signin(clock kernel.Clock, gate access.Gate) (*access.Signin, error) {
	u, err := url.Parse(s.cfg.PublicURL)
	if err != nil {
		return nil, err
	}
	deps := access.SigninDeps{Store: s.store.Access(), Clock: clock, Pub: s.bus,
		Mailer: signinMail{m: s.mailer}, Gate: gate,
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

// signinMail sends sign-in links through the server's one SMTP mailer.
type signinMail struct{ m account.Mailer }

// Configured reports whether email is set up (CADENZA_SMTP_URL).
func (s signinMail) Configured() bool { return s.m != nil && s.m.Enabled() }

// Send passes one sign-in message to the mailer.
func (s signinMail) Send(ctx context.Context, m access.Mail) error {
	if !s.Configured() {
		return kernel.Unavailable("email is not set up").WithFix("set CADENZA_SMTP_URL and CADENZA_SMTP_FROM")
	}
	return s.m.Send(ctx, account.Mail{To: m.To, Subject: m.Subject, Text: m.Text})
}
