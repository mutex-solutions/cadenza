package testkit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/account"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Mails is a fake account.Mailer that keeps what it was asked to send.
type Mails struct {
	mu   sync.Mutex
	Off  bool // Enabled reports false, as with no SMTP set up
	Sent []account.Mail
}

// Enabled reports whether email is on.
func (m *Mails) Enabled() bool { return !m.Off }

// Send records the mail.
func (m *Mails) Send(_ context.Context, mail account.Mail) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Sent = append(m.Sent, mail)
	return nil
}

// Last is the last mail sent, or the zero Mail.
func (m *Mails) Last() account.Mail {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Sent) == 0 {
		return account.Mail{}
	}
	return m.Sent[len(m.Sent)-1]
}

// BlobBytes reads and writes the bytes in Blobs, as account.Blobs.
type BlobBytes struct{ *Blobs }

// Open returns a stored file's bytes.
func (b BlobBytes) Open(_ context.Context, sha string) (io.ReadCloser, error) {
	data, ok := b.Get(sha)
	if !ok {
		return nil, kernel.NotFound("file %s is not stored", sha)
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

// Put stores bytes after checking their size and hash.
func (b BlobBytes) Put(_ context.Context, sha string, size int64, r io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(r, size+1))
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if int64(len(data)) != size || hex.EncodeToString(sum[:]) != sha {
		return kernel.Invalid("file %s does not match", sha)
	}
	b.Blobs.Put(sha, data)
	return nil
}

// newAccounts wires the account context onto e's store, in Public mode
// unless mode says otherwise.
func (e *Env) newAccounts(t testing.TB, cfg account.Config) *account.Service {
	t.Helper()
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Mailer: e.Mail,
		Archive: e.Store.Archive(), Blobs: BlobBytes{e.Blobs}, Clock: e.Clock, Config: cfg})
	if err := svc.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return svc
}

// Member makes another account on the server, as invite and sign-up would,
// and returns its id and a web session token.
func (e *Env) Member(t testing.TB, email, role string) (kernel.OwnerID, string) {
	t.Helper()
	ctx := context.Background()
	e.Owner(t)
	if !e.Accounts.Public() {
		t.Fatal("testkit: Member needs Public mode")
	}
	a, err := e.Accounts.Create(ctx, account.NewAccount{Email: email, Name: email, Role: role})
	if err != nil {
		t.Fatal(err)
	}
	tok, err := e.SignIn(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	return a.ID, tok
}

// SignIn signs an account in on a new browser, as a finished email link
// would, and returns the browser's session token.
func (e *Env) SignIn(id kernel.OwnerID) (string, error) {
	g, err := e.Signin.Open(context.Background(), access.Client{UserAgent: "testkit"}, id, spec.MethodEmail)
	return g.Token, err
}

// Public switches the server to Public mode, as its owner, and returns the
// owner's id and token.
func (e *Env) Public(t testing.TB) (kernel.OwnerID, string) {
	t.Helper()
	owner, tok := e.Owner(t)
	if _, err := e.Accounts.SetMode(context.Background(), owner, spec.ModePublic); err != nil {
		t.Fatal(err)
	}
	return owner, tok
}
