package usecase

import (
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// NewAccess builds the access context: suspended accounts are refused, and
// in Local mode the console key approves devices.
func NewAccess(st access.Store, clock kernel.Clock, bus *eventlog.Bus, accounts *account.Service, console ConsoleKey) *access.Service {
	svc := access.NewService(st, clock, bus)
	svc.UseGate(accounts)
	svc.UseLocalMode(func() bool { return accounts != nil && !accounts.Public() })
	if console != "" {
		svc.EnableLocalMode(string(console))
	}
	return svc
}

// SigninPorts are what signing in is built from.
type SigninPorts struct {
	Store    access.Store
	Clock    kernel.Clock
	Bus      *eventlog.Bus
	Passkeys access.Passkeys
	SSO      access.SSO
	Mailer   account.Mailer
	Accounts *account.Service
	// Access emails an account through signing in when a device joins it by code.
	Access *access.Service
}

// NewSignin builds signing in: passkeys, the email link, SSO and devices.
func NewSignin(s Settings, p SigninPorts) *access.Signin {
	local := func() bool { return p.Accounts != nil && !p.Accounts.Public() }
	sg := access.NewSignin(access.SigninDeps{HomePassword: s.HomePassword, HomePasswordBlocked: s.HomePasswordBlocked,
		Store: p.Store, Clock: p.Clock, Pub: p.Bus, Mailer: signinMail{m: p.Mailer},
		Gate: p.Accounts, Invites: p.Accounts, SSO: p.SSO, Passkeys: p.Passkeys, BaseURL: s.PublicURL, WebURL: s.WebURL,
		AllowHTTPIssuer: s.SSOAllowHTTP, Local: local, OwnerEmail: s.OwnerEmail, OpenSignup: s.OpenSignup})
	if p.Accounts != nil {
		p.Accounts.UseInviteSignIn(sg.CanAcceptInvites)
	}
	if p.Access != nil {
		p.Access.UseNotices(sg)
	}
	return sg
}
