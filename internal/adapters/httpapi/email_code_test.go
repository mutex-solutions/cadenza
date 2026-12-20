package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

const (
	codeOwner  = "me@example.com"
	testAppKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

// codeBrowser is a browser on a server whose owner verified codeOwner.
func codeBrowser(t *testing.T) *browserHarness {
	t.Helper()
	b := newBrowser(t)
	a := b.Store.Access()
	o, err := a.GetOwner(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetPendingAccountEmail(ctx, o.ID, codeOwner); err != nil {
		t.Fatal(err)
	}
	if ok, err := a.VerifyAccountEmail(ctx, o.ID, codeOwner); err != nil || !ok {
		t.Fatalf("verify: %v %v", ok, err)
	}
	return b
}

// sent decodes an answer to email-link or setup-email.
func sent(t *testing.T, res *http.Response) (spec.EmailCodeSent, []string) {
	t.Helper()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("asking for a code: %d %s", res.StatusCode, raw)
	}
	var keys map[string]any
	_ = json.Unmarshal(raw, &keys)
	var out spec.EmailCodeSent
	if err := json.Unmarshal(raw, &out); err != nil || out.Attempt == "" {
		t.Fatalf("answer: %s", raw)
	}
	names := make([]string, 0, len(keys))
	for k := range keys {
		names = append(names, k)
	}
	slices.Sort(names)
	return out, names
}

// lastCode is the 6-digit code in the newest email.
func lastCode(t *testing.T, m *testkit.Mail) string {
	t.Helper()
	all := m.Sent()
	for _, f := range strings.Fields(all[len(all)-1].Text) {
		if len(f) == 6 && strings.Trim(f, "0123456789") == "" {
			return f
		}
	}
	t.Fatalf("no code in %q", all[len(all)-1].Text)
	return ""
}

// An unknown address gets the same answer as a known one, and no email.
// The code then signs the browser that asked in, once.
func TestEmailCodeSignsInTheBrowserThatAsked(t *testing.T) {
	b := codeBrowser(t)
	known, kk := sent(t, b.do(t, "POST", "/api/v1/auth/email", spec.EmailLinkInput{Email: codeOwner}, nil))
	unknown, uk := sent(t, b.do(t, "POST", "/api/v1/auth/email", spec.EmailLinkInput{Email: "nobody@example.com"}, nil))
	if !slices.Equal(kk, uk) || len(known.Attempt) != len(unknown.Attempt) || known.ResendIn != unknown.ResendIn || known.Expires != unknown.Expires {
		t.Fatalf("the answers differ: %+v %v and %+v %v", known, kk, unknown, uk)
	}
	if n := len(b.SigninMail.Sent()); n != 1 {
		t.Fatalf("sent %d emails, want only the known address's", n)
	}
	code := lastCode(t, b.SigninMail)
	if res := b.do(t, "POST", "/api/v1/auth/email/code", spec.EmailCodeInput{Attempt: unknown.Attempt, Code: code}, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the code with another attempt: %d", res.StatusCode)
	}
	res := b.do(t, "POST", "/api/v1/auth/email/code", spec.EmailCodeInput{Attempt: known.Attempt, Code: code}, nil)
	if res.StatusCode != http.StatusOK || cookieNamed(res, "__Host-cadenza_session") == nil {
		t.Fatalf("sign in with the code: %d", res.StatusCode)
	}
	if res := b.do(t, "GET", "/api/v1/me", nil, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("me after the code: %d", res.StatusCode)
	}
	if res := b.do(t, "POST", "/api/v1/auth/email/code", spec.EmailCodeInput{Attempt: known.Attempt, Code: code}, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the code twice: %d", res.StatusCode)
	}
	_, tok, _ := strings.Cut(b.SigninMail.Sent()[0].Text, access.EmailLinkPath+"#token=")
	if res := b.do(t, "POST", "/api/v1/auth/email/finish", spec.EmailLinkFinishInput{Token: strings.Fields(tok)[0]}, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the link after the code: %d", res.StatusCode)
	}
}

// The phone app asks for a code with no browser: the email has no link,
// and the code, with the app's attempt, gets the app its tokens.
func TestEmailCodeSignsInAnApp(t *testing.T) {
	b := codeBrowser(t)
	app := &http.Client{Transport: b.client.Transport}
	post := func(path string, in any) *http.Response {
		raw, _ := json.Marshal(in)
		req, _ := http.NewRequest("POST", b.srv.URL+path, strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		res, err := app.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	s, _ := sent(t, post("/api/v1/auth/email", spec.EmailLinkInput{Email: codeOwner, AppKey: testAppKey}))
	mail := b.SigninMail.Sent()[0].Text
	if strings.Contains(mail, "#token=") || strings.Contains(mail, "http") && strings.Contains(mail, access.EmailLinkPath) {
		t.Fatalf("an app's email has a link: %q", mail)
	}
	code := lastCode(t, b.SigninMail)
	if res := b.do(t, "POST", "/api/v1/auth/email/code", spec.EmailCodeInput{Attempt: s.Attempt, Code: code}, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("an app's code in a browser: %d", res.StatusCode)
	}
	s, _ = sent(t, post("/api/v1/auth/email", spec.EmailLinkInput{Email: codeOwner, AppKey: testAppKey}))
	res := post("/api/v1/auth/app/token", spec.AppTokenInput{Grant: spec.GrantEmailCode, Attempt: s.Attempt, Code: lastCode(t, b.SigninMail), DeviceName: "Pixel", AppKey: testAppKey})
	var out spec.AppTokenOutput
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != http.StatusOK || out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatalf("app token: %d %+v %v", res.StatusCode, out, err)
	}
	req, _ := http.NewRequest("GET", b.srv.URL+"/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+out.AccessToken)
	me, err := app.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	me.Body.Close()
	if me.StatusCode != http.StatusOK {
		t.Fatalf("me with the app's token: %d", me.StatusCode)
	}
}

// Five wrong codes end the attempt: the right code and the link then fail.
func TestEmailCodeLocksAfterFiveWrongCodes(t *testing.T) {
	b := codeBrowser(t)
	s, _ := sent(t, b.do(t, "POST", "/api/v1/auth/email", spec.EmailLinkInput{Email: codeOwner}, nil))
	code := lastCode(t, b.SigninMail)
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for i := range access.EmailCodeTries {
		if res := b.do(t, "POST", "/api/v1/auth/email/code", spec.EmailCodeInput{Attempt: s.Attempt, Code: wrong}, nil); res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("wrong code %d: %d", i, res.StatusCode)
		}
	}
	if res := b.do(t, "POST", "/api/v1/auth/email/code", spec.EmailCodeInput{Attempt: s.Attempt, Code: code}, nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the right code after the lockout: %d", res.StatusCode)
	}
}

// On a server set up by email, the code from the setup email, with its
// attempt, makes the owner in the browser that asked, without a password.
func TestSetupByEmailCode(t *testing.T) {
	h, browser := ownerEmailHarness(t)
	code, body := post(t, browser, h.srv.URL+"/api/v1/auth/setup/email", spec.SetupEmailInput{Email: setupOwner})
	wantCode(t, "asking for the code", http.StatusOK, code, body)
	var s spec.EmailCodeSent
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	setup := h.srv.URL + "/api/v1/auth/setup"
	postWant(t, "not a code", http.StatusBadRequest, browser, setup, spec.SetupInput{Attempt: s.Attempt, EmailCode: "12345x"})
	wrong := "000000"
	if lastCode(t, h.SigninMail) == wrong {
		wrong = "111111"
	}
	postWant(t, "a wrong code", http.StatusUnauthorized, browser, setup, spec.SetupInput{Attempt: s.Attempt, EmailCode: wrong})
	postWant(t, "the code with a password", http.StatusBadRequest, browser, setup,
		spec.SetupInput{Attempt: s.Attempt, EmailCode: lastCode(t, h.SigninMail), Password: "correct horse battery"})
	code, body = post(t, browser, setup, spec.SetupInput{Attempt: s.Attempt, EmailCode: lastCode(t, h.SigninMail)})
	wantCode(t, "setup with the code", http.StatusOK, code, body)
	setupVersion(t, h, false)
}
