// Account creation must not slip between the Local account count and the mode write.
package access_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

type pausedModeWrite struct {
	account.Settings
	counted, resume chan struct{}
}

func (p pausedModeWrite) SetSetting(ctx context.Context, key, value string) error {
	if value == account.ModeLocal {
		close(p.counted)
		<-p.resume
	}
	return p.Settings.SetSetting(ctx, key, value)
}

func TestLocalSwitchExcludesAccountCreation(t *testing.T) {
	for _, path := range []string{"invite link", "email invite", "open signup", "create", "company sign-in"} {
		t.Run(path, func(t *testing.T) {
			e := newSigninEnv(t)
			write := pausedModeWrite{e.Store.Settings(), make(chan struct{}), make(chan struct{})}
			e.Accounts = account.NewService(account.Deps{Store: e.Store.Account(), Clock: e.Clock, Settings: write,
				Mailer: e.Mail, Config: account.Config{DefaultMode: account.ModePublic, PublicURL: e.BaseURL}})
			must(t, e.Accounts.Load(ctx))
			e.sg = access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, SSO: e.sso,
				BaseURL: e.BaseURL, Gate: e.Accounts, Invites: e.Accounts, Local: func() bool { return !e.Accounts.Public() }})
			e.Accounts.UseInviteSignIn(func(context.Context) (bool, error) { return true, nil })
			owner := e.owner.Owner
			link, err := e.sg.NewInviteLink(ctx, owner, account.InviteLinkInput{})
			must(t, err)
			in := access.LinkSignup{Token: strings.TrimPrefix(link.Link, e.BaseURL+"/signin/email#token="), Name: "Bo"}
			invite, err := e.Accounts.Invite(ctx, owner, account.InviteInput{Email: "bo@example.org"})
			must(t, err)
			withSSO(t, e)
			done := make(chan error, 1)
			go func() {
				_, modeErr := e.Accounts.SetMode(ctx, owner, account.ModeLocal)
				done <- modeErr
			}()
			select {
			case err := <-done:
				t.Fatalf("did not reach mode write: %v", err)
			case <-write.counted:
			}
			switch path {
			case "invite link":
				_, _, err = e.sg.JoinByLink(ctx, browser(), in)
			case "email invite":
				_, err = e.Accounts.AcceptInvite(ctx, strings.TrimPrefix(invite.Link, e.BaseURL+account.InvitePath), "bo@example.org", "Bo")
			case "open signup":
				_, err = e.Accounts.SignUp(ctx, "bo@example.org")
			case "create":
				_, err = e.Accounts.Create(ctx, account.NewAccount{Name: "Bo"})
			case "company sign-in":
				_, _, err = ssoRound(t, e, browser(), nil, "good-code")
			}
			close(write.resume)
			must(t, <-done)
			n, countErr := e.Store.Account().CountAccounts(ctx)
			must(t, countErr)
			if !kernel.Is(err, kernel.KindConflict) || n != 1 || e.Accounts.Public() {
				t.Errorf("join: %v; %s mode has %d accounts", err, e.Accounts.Mode(), n)
			}
			if path == "company sign-in" {
				e.sso.claims.Subject, e.sso.claims.Email = "sub-bo", "bo@acme.dev"
				_, _, err = ssoRound(t, e, browser(), nil, "good-code")
				wantKind(t, err, kernel.KindConflict)
			}
			if path == "invite link" {
				_, err = e.Accounts.SetMode(ctx, owner, account.ModePublic)
				must(t, err)
				_, _, err = e.sg.JoinByLink(ctx, browser(), in)
				must(t, err)
			}
		})
	}
}
