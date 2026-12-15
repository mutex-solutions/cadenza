package testkit

import (
	"context"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/adapter/hostclient"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/sharing"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// wireSharing builds the sharing service. Share hosts are reached over real
// HTTP, so a test points a host at another Env served by httptest.
func (e *Env) wireSharing() {
	e.Mail = &Mail{}
	e.Sharing = sharing.NewService(sharing.Deps{Store: e.Store.Sharing(), Artifacts: e.Library, Files: e.Files,
		Remote: hostclient.New(nil, "test"), Renderer: Markdown{}, Mailer: e.Mail, Clock: e.Clock, Publisher: e.Bus, BaseURL: e.BaseURL})
}

// Account makes another account on this server, with a handle, and returns
// its id and a web session token. Until accounts arrive (build step 4) an
// account is an owner id with a web session of its own.
func (e *Env) Account(t testing.TB, handle string) (kernel.OwnerID, string) {
	t.Helper()
	ctx := context.Background()
	id := kernel.OwnerID(kernel.NewID("o"))
	token := kernel.NewSecret(access.PrefixWebSession)
	now := e.Clock.Now()
	ws := &access.WebSession{TokenHash: kernel.HashSecret(token), Owner: id, CreatedAt: now, ExpiresAt: now.Add(access.WebSessionTTL)}
	if err := e.Store.Access().CreateWebSession(ctx, ws); err != nil {
		t.Fatal(err)
	}
	e.Handle(t, id, handle)
	return id, token
}

// Handle gives an account a handle and an email of handle@example.com.
func (e *Env) Handle(t testing.TB, id kernel.OwnerID, handle string) {
	t.Helper()
	email := handle + "@example.com"
	if _, err := e.Sharing.SetPeople(context.Background(), id, spec.PeopleInput{Handle: &handle, Name: &handle, Email: &email}); err != nil {
		t.Fatal(err)
	}
}

// Mail records the email the server sends.
type Mail struct {
	mu   sync.Mutex
	sent []sharing.Mail
}

// Send records m.
func (m *Mail) Send(_ context.Context, msg sharing.Mail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
	return nil
}

// Sent returns a copy of what was sent.
func (m *Mail) Sent() []sharing.Mail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]sharing.Mail(nil), m.sent...)
}
