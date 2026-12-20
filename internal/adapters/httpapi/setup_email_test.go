package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const setupOwner = "owner@example.com"

// ownerEmailHarness is a fresh Local-mode server locked to setupOwner
// (CADENZA_OWNER_EMAIL), set up by email, and a browser with a cookie jar.
func ownerEmailHarness(t *testing.T) (*harness, *http.Client) {
	t.Helper()
	return ownerAddressHarness(t, func() bool { return true }, nil)
}

// ownerAddressHarness is a fresh server with CADENZA_OWNER_EMAIL: in Local
// mode when local says so, Public when it is nil. change adjusts the rest.
func ownerAddressHarness(t *testing.T, local func() bool, change func(*testkit.Env, *httpapi.Deps)) (*harness, *http.Client) {
	t.Helper()
	e := testkit.New(t)
	sg := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Mailer: e.SigninMail,
		BaseURL: e.BaseURL, Gate: e.Accounts, Invites: e.Accounts, OwnerEmail: setupOwner, Local: local})
	h := harnessFor(t, e, func(d *httpapi.Deps) {
		d.Signin = sg
		if change != nil {
			change(e, d)
		}
	})
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return h, &http.Client{Jar: jar}
}

// post sends body as JSON from a browser that is not on the server's own
// computer and returns the status and the body.
func post(t *testing.T, c *http.Client, url string, body any) (int, string) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "198.51.100.4")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(out)
}

func setupToken(t *testing.T, m *testkit.Mail) string {
	t.Helper()
	sent := m.Sent()
	if len(sent) == 0 {
		t.Fatal("no setup email")
	}
	_, tok, ok := strings.Cut(sent[len(sent)-1].Text, access.SetupEmailPath+"#token=")
	if !ok {
		t.Fatalf("no setup link in %q", sent[len(sent)-1].Text)
	}
	tok, email, _ := strings.Cut(strings.Fields(tok)[0], "&")
	if email != "email="+url.QueryEscape(setupOwner) {
		t.Fatalf("the link's fragment ends %q, want the owner's address", email)
	}
	return tok
}

// The whole first run of a server locked to its owner's address: the setup
// token and the server's own computer don't work, another address is
// refused without learning the right one, and the emailed link, in the
// browser that asked, makes that address the owner and signs it in.
func TestSetupByEmailEndToEnd(t *testing.T) {
	h, browser := ownerEmailHarness(t)
	setupVersion(t, h, true)
	setup := h.srv.URL + "/api/v1/auth/setup"
	const pw = "correct horse battery"
	postWant(t, "the setup token", http.StatusForbidden, browser, setup, spec.SetupInput{SetupToken: h.Access.NewSetupToken()})
	code, _ := h.call(t, "POST", "/api/v1/auth/setup", "", spec.SetupInput{}, nil)
	wantCode(t, "the server's own computer", http.StatusForbidden, code, "")
	code, body := post(t, browser, h.srv.URL+"/api/v1/auth/setup/email", spec.SetupEmailInput{Email: "intruder@example.org"})
	wantCode(t, "another address", http.StatusOK, code, body)
	if strings.Contains(body, setupOwner) || len(h.SigninMail.Sent()) != 0 {
		t.Fatalf("another address learned something or got an email: %s", body)
	}
	token := askLink(t, h, browser, "OWNER@example.com")

	other, _ := cookiejar.New(nil)
	postWant(t, "the link in another browser", http.StatusUnauthorized, &http.Client{Jar: other}, setup,
		spec.SetupInput{EmailToken: token})
	token = askLink(t, h, browser, setupOwner)
	postWant(t, "a password (the owner has none; the link must survive it)", http.StatusBadRequest, browser, setup,
		spec.SetupInput{Password: pw, EmailToken: token})
	code, body = post(t, browser, setup, spec.SetupInput{EmailToken: token})
	wantCode(t, "setup with the link", http.StatusOK, code, body)
	var out spec.LoginOutput
	if err := json.Unmarshal([]byte(body), &out); err != nil || out.Token == "" {
		t.Fatalf("setup answer: %s", body)
	}
	var me spec.Me
	if code, _ := h.call(t, "GET", "/api/v1/me", out.Token, nil, &me); code != http.StatusOK || me.Email != setupOwner || me.Role != "owner" {
		t.Fatalf("me: %d %+v", code, me)
	}
	if code, _ := post(t, browser, setup, spec.SetupInput{EmailToken: token}); code == http.StatusOK {
		t.Fatal("the link worked twice")
	}
	setupVersion(t, h, false)
	// In Local mode a password only works on the server's own computer.
	passwordlessAfterSetup(t, h, browser, out.Token, http.StatusForbidden)
}

// passwordlessAfterSetup checks the owner set up by email has no password:
// the sign-in page offers none, a password login fails, the settings say so,
// and the owner signs in again with an emailed link.
func passwordlessAfterSetup(t *testing.T, h *harness, browser *http.Client, token string, passwordRefused int) {
	t.Helper()
	var m spec.SigninMethods
	if code, _ := h.call(t, "GET", "/api/v1/auth/methods", "", nil, &m); code != http.StatusOK || m.Password || !m.EmailLink {
		t.Fatalf("methods: %d %+v", code, m)
	}
	postWant(t, "a password login", passwordRefused, browser, h.srv.URL+"/api/v1/auth/login", spec.LoginInput{Password: ""})
	postWant(t, "a password login", passwordRefused, browser, h.srv.URL+"/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"})
	var st spec.SigninSettings
	if code, _ := h.call(t, "GET", "/api/v1/auth/settings", token, nil, &st); code != http.StatusOK || st.OwnerPassword || st.Password || !st.EmailLink || !st.Passkey {
		t.Fatalf("settings: %d %+v", code, st)
	}
	postWant(t, "an email link", http.StatusOK, browser, h.srv.URL+"/api/v1/auth/email", spec.EmailLinkInput{Email: setupOwner})
	sent := h.SigninMail.Sent()
	_, tok, ok := strings.Cut(sent[len(sent)-1].Text, access.EmailLinkPath+"#token=")
	if !ok {
		t.Fatalf("no sign-in link in %q", sent[len(sent)-1].Text)
	}
	postWant(t, "finishing the email link", http.StatusOK, browser, h.srv.URL+"/api/v1/auth/email/finish", spec.EmailLinkFinishInput{Token: strings.Fields(tok)[0]})
}

// setupVersion checks that version says setup by email is (or no longer is)
// needed.
func setupVersion(t *testing.T, h *harness, needed bool) {
	t.Helper()
	var v spec.Version
	if code, _ := h.call(t, "GET", "/api/v1/version", "", nil, &v); code != http.StatusOK || v.SetupNeeded != needed || v.SetupByEmail != needed {
		t.Fatalf("version: %d %+v", code, v)
	}
}

// askLink asks for the setup link for email and returns its token.
func askLink(t *testing.T, h *harness, browser *http.Client, email string) string {
	t.Helper()
	postWant(t, "asking for the link", http.StatusOK, browser, h.srv.URL+"/api/v1/auth/setup/email", spec.SetupEmailInput{Email: email})
	return setupToken(t, h.SigninMail)
}

// postWant posts body and fails unless the answer has status want.
func postWant(t *testing.T, what string, want int, c *http.Client, url string, body any) {
	t.Helper()
	code, out := post(t, c, url, body)
	wantCode(t, what, want, code, out)
}

func wantCode(t *testing.T, what string, want, code int, body string) {
	t.Helper()
	if code != want {
		t.Fatalf("%s: %d, want %d: %s", what, code, want, body)
	}
}

// Without CADENZA_OWNER_EMAIL, setup is as before: no email step, the token
// works, and setup-email is refused.
func TestSetupWithoutOwnerEmailKeepsTheToken(t *testing.T) {
	h := newHarness(t)
	var v spec.Version
	if code, _ := h.call(t, "GET", "/api/v1/version", "", nil, &v); code != http.StatusOK || !v.SetupNeeded || v.SetupByEmail {
		t.Fatalf("version: %d %+v", code, v)
	}
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar}
	if code, _ := post(t, browser, h.srv.URL+"/api/v1/auth/setup/email", spec.SetupEmailInput{Email: setupOwner}); code != http.StatusForbidden {
		t.Fatalf("setup-email on a token server: %d", code)
	}
	if code, _ := post(t, browser, h.srv.URL+"/api/v1/auth/setup", spec.SetupInput{Password: "correct horse battery", SetupToken: h.Access.NewSetupToken()}); code != http.StatusOK {
		t.Fatalf("setup with the token: %d", code)
	}
}
