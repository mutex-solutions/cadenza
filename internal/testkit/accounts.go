package testkit

import (
	"context"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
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

// Count is how many mails were sent.
func (m *Mails) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.Sent)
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

// newAccounts wires the account context onto e's store, in Public mode
// unless mode says otherwise.
func (e *Env) newAccounts(t testing.TB, cfg account.Config, dropper *files.Dropper) *account.Service {
	t.Helper()
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Mailer: e.Mail,
		Archive: e.Store.Archive(), Blobs: e.Blobs, Sweeper: dropper, Remover: sharing.NewTakedowns(e.Store.Sharing(), e.Clock),
		Bus: e.Bus, Renderer: Markdown{}, Clock: e.Clock, Config: cfg})
	svc.UseInviteSignIn(func(ctx context.Context) (bool, error) { return e.Signin.CanAcceptInvites(ctx) })
	if err := svc.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return svc
}

// AddAccounts gives st members with the ids, for a test of one service that
// stores for them: nothing is stored for an account that isn't there.
func AddAccounts(t testing.TB, st interface{ Account() account.Store }, ids ...kernel.OwnerID) {
	t.Helper()
	for _, id := range ids {
		if err := st.Account().CreateAccount(context.Background(), &account.Account{ID: id, Role: account.RoleMember, CreatedAt: Start}); err != nil {
			t.Fatal(err)
		}
	}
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
	g, err := e.Signin.Open(context.Background(), access.Client{UserAgent: "testkit"}, id, access.MethodEmail)
	return g.Token, err
}

// Public switches the server to Public mode, as its owner, and returns the
// owner's id and token.
func (e *Env) Public(t testing.TB) (kernel.OwnerID, string) {
	t.Helper()
	owner, tok := e.Owner(t)
	if _, err := e.Accounts.SetMode(context.Background(), owner, account.ModePublic); err != nil {
		t.Fatal(err)
	}
	return owner, tok
}
