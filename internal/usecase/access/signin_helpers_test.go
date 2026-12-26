package access_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/webauthn"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/testkit/softauthn"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const origin = "https://cadenza.test"

// signinEnv is a server with passkeys, an outbox and a fake SSO provider,
// and its owner (password "correct horse battery") signed in on one browser.
type signinEnv struct {
	*testkit.Env
	sg    *access.Signin
	sso   *fakeSSO
	dev   *softauthn.Authenticator
	owner *accessdomain.Principal
}

func newSigninEnv(t *testing.T) *signinEnv {
	t.Helper()
	e := testkit.New(t)
	pk, err := webauthn.New(webauthn.Config{RPID: "cadenza.test", RPName: "Cadenza", Origins: []string{origin}})
	if err != nil {
		t.Fatal(err)
	}
	sso := &fakeSSO{}
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Passkeys: pk, Mailer: e.SigninMail,
		SSO: sso, BaseURL: origin, Gate: e.Accounts, Invites: e.Accounts})
	se := &signinEnv{Env: e, sg: sg, sso: sso, dev: softauthn.New()}
	if err := e.Access.Setup(ctx, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	g, _, err := sg.PasswordLogin(ctx, browser(), "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	se.owner = se.auth(t, g.Token)
	return se
}

// browser is a desktop browser with a sign-in cookie.
func browser() access.Client {
	return access.Client{IP: "203.0.113.7", UserAgent: "Mozilla/5.0 (X11; Linux x86_64) Firefox/140.0", Binding: "cookie-1"}
}

func (e *signinEnv) auth(t *testing.T, token string) *accessdomain.Principal {
	t.Helper()
	p, err := e.Access.Authenticate(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// addPasskey registers a passkey on e.dev for the owner and returns the answer.
func (e *signinEnv) addPasskey(t *testing.T) access.PasskeyAdded {
	t.Helper()
	start, err := e.sg.AddPasskeyStart(ctx, e.owner, "Laptop")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := e.dev.Create(start.Options, origin)
	if err != nil {
		t.Fatal(err)
	}
	out, err := e.sg.AddPasskeyFinish(ctx, e.owner, access.CeremonyInput{CeremonyID: start.CeremonyID, Response: resp})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// passkeyLogin signs in with e.dev, with tampering options.
func (e *signinEnv) passkeyLogin(t *testing.T, c access.Client, opts ...softauthn.Option) (access.Grant, error) {
	t.Helper()
	start, err := e.sg.PasskeyLoginStart(ctx)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := e.dev.Get(start.Options, origin, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return e.sg.PasskeyLoginFinish(ctx, c, access.CeremonyInput{CeremonyID: start.CeremonyID, Response: resp})
}

// logKinds lists the owner's security log kinds, newest first.
func (e *signinEnv) logKinds(t *testing.T) []string {
	t.Helper()
	log, err := e.sg.SecurityLog(ctx, e.owner.Owner)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, l := range log.Entries {
		kinds = append(kinds, l.Kind)
	}
	return kinds
}

func wantKind(t *testing.T, err error, k kernel.Kind) {
	t.Helper()
	if !kernel.Is(err, k) {
		t.Fatalf("want %s, got %v", k, err)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantMe(t *testing.T, e *signinEnv, email, pending string) {
	t.Helper()
	me, err := e.sg.Me(ctx, e.owner)
	must(t, err)
	if me.Email != email || me.PendingEmail != pending {
		t.Fatalf("me = email %q pending %q, want %q %q", me.Email, me.PendingEmail, email, pending)
	}
}

// linkToken pulls the token out of the last sign-in email.
func linkToken(t *testing.T, m *testkit.Mail) string {
	t.Helper()
	return mailToken(t, m, access.EmailLinkPath)
}

// verifyToken pulls the token out of the last verification email.
func verifyToken(t *testing.T, m *testkit.Mail) string {
	t.Helper()
	return mailToken(t, m, access.EmailVerifyPath)
}

// mailToken finds the newest email whose link opens path and returns its token.
func mailToken(t *testing.T, m *testkit.Mail, path string) string {
	t.Helper()
	sent := m.Sent()
	for i := len(sent) - 1; i >= 0; i-- {
		if !strings.Contains(sent[i].Text, path+"#token=") {
			continue
		}
		_, tok, ok := strings.Cut(sent[i].Text, "#token=")
		if !ok {
			t.Fatalf("no link in %q", sent[i].Text)
		}
		tok, _, _ = strings.Cut(strings.Fields(tok)[0], "&")
		return tok
	}
	t.Fatalf("no email with %s in %d sent", path, len(sent))
	return ""
}

// mailCode is the 6-digit code in the newest email.
func mailCode(t *testing.T, m *testkit.Mail) string {
	t.Helper()
	sent := m.Sent()
	if len(sent) == 0 {
		t.Fatal("no email sent")
	}
	for _, f := range strings.Fields(sent[len(sent)-1].Text) {
		if len(f) == 6 && strings.Trim(f, "0123456789") == "" {
			return f
		}
	}
	t.Fatalf("no code in %q", sent[len(sent)-1].Text)
	return ""
}

// emailLink asks for a browser's sign-in email.
func emailLink(sg *access.Signin, c access.Client, addr string) error {
	_, err := sg.EmailLink(ctx, c, addr, "")
	return err
}

// setupLink asks for the owner's setup email.
func setupLink(sg *access.Signin, c access.Client, addr string) error {
	_, err := sg.SetupEmailLink(ctx, c, addr)
	return err
}

// fakeSSO is a provider that answers with the claims it is given, and
// records what it was asked.
type fakeSSO struct {
	claims   access.SSOClaims
	lastReq  access.SSORequest
	verifier string
}

func (f *fakeSSO) AuthURL(_ context.Context, c access.SSOConfig, r access.SSORequest) (string, error) {
	f.lastReq = r
	return c.Issuer + "/auth?state=" + r.State, nil
}

func (f *fakeSSO) Exchange(_ context.Context, _ access.SSOConfig, code, verifier, _ string) (*access.SSOClaims, error) {
	if code != "good-code" {
		return nil, kernel.Unauthorized("the provider refused the code")
	}
	f.verifier = verifier
	c := f.claims
	return &c, nil
}

func wantNoDeviceNotice(t *testing.T, mail *testkit.Mail, before int) {
	t.Helper()
	if len(mail.Sent()) != before {
		t.Error("unexpected device notice")
	}
}
