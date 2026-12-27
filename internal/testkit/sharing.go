package testkit

import (
	"bytes"
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/hostclient"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/sealed"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// wireSharing builds the sharing service. Share hosts are reached over real
// HTTP, so a test points a host at another Env served by httptest.
func (e *Env) wireSharing() {
	hc := hostclient.New(nil, "test")
	sealer, err := sealed.New(bytes.Repeat([]byte{7}, sealed.KeySize))
	if err != nil {
		panic(err)
	}
	e.Sharing = sharing.NewService(sharing.Deps{Store: e.Store.Sharing(), Artifacts: e.Library, Files: e.Files,
		Remote: hc, Connector: hc, LinkChecker: hc, NameReader: hc, Renderer: Markdown{}, Mailer: e.Mail, Sealer: sealer, Accounts: e.Accounts, Clock: e.Clock,
		Publisher: e.Bus, NewcomersCanJoin: func(context.Context) (bool, error) { return !e.SignupClosed, nil }, BaseURL: e.BaseURL, Invites: sharingdomain.InviteRules{}, AllowLoopback: true})
	e.Accounts.OnCopyRemoved(e.Sharing.TellRemoved)
	e.Accounts.OnHandleImported(e.Sharing.KeepImported)
	e.Signin.OnSSOJoin(e.Sharing.KeepCompanyName)
	e.Signin.OnEmailProved(e.Sharing.OfferWaiting)
}

// Person makes another account (Public mode) with a handle and the email
// handle@example.com, and returns its id and a web session token.
func (e *Env) Person(t testing.TB, handle string) (kernel.OwnerID, string) {
	t.Helper()
	if !e.Accounts.Public() {
		e.Public(t)
	}
	id, tok := e.Member(t, handle+"@example.com", account.RoleMember)
	e.Handle(t, id, handle)
	return id, tok
}

// Handle gives an account a handle, a name and the email handle@example.com.
func (e *Env) Handle(t testing.TB, id kernel.OwnerID, handle string) {
	t.Helper()
	email := handle + "@example.com"
	if _, err := e.Sharing.SetPeople(context.Background(), id, sharing.PeopleInput{Handle: &handle, Name: &handle, Email: &email}); err != nil {
		t.Fatal(err)
	}
}
