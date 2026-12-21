package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// setupFromElsewhere posts first-run setup as a browser that isn't on the
// server's own computer (as Docker's port forwarding makes it), and returns
// the status and the cookies it got.
func setupFromElsewhere(t *testing.T, h *harness, token string) (int, map[string]*http.Cookie) {
	t.Helper()
	body := `{"password":"correct horse battery","setup_token":"` + token + `"}`
	req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/auth/setup", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "192.168.1.20")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	cookies := map[string]*http.Cookie{}
	for _, c := range res.Cookies() {
		cookies[c.Name] = c
	}
	return res.StatusCode, cookies
}

func TestSetupFromBehindAProxyNeedsTheToken(t *testing.T) {
	h := newHarness(t)
	if code, _ := setupFromElsewhere(t, h, ""); code != http.StatusForbidden {
		t.Fatalf("a forwarded caller without the token claims the server: %d", code)
	}
	if code, _ := setupFromElsewhere(t, h, h.Access.NewSetupToken()); code != http.StatusOK {
		t.Fatalf("with the token from the log, setup works: %d", code)
	}
}

// The version call tells a browser whether its setup needs the token, by the
// test setup applies: the page's hint and the answer to saving agree.
func TestVersionSaysWhenSetupNeedsTheToken(t *testing.T) {
	h := newHarness(t)
	version := func(forwardedFor string) spec.Version {
		t.Helper()
		req, _ := http.NewRequest("GET", h.srv.URL+"/api/v1/version", nil)
		if forwardedFor != "" {
			req.Header.Set("X-Forwarded-For", forwardedFor)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var v spec.Version
		if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := version(""); !v.SetupNeeded || v.SetupTokenNeeded {
		t.Fatalf("on the server's own computer: %+v", v)
	}
	if v := version("192.168.1.20"); !v.SetupNeeded || !v.SetupTokenNeeded {
		t.Fatalf("from elsewhere: %+v", v)
	}
	if code, _ := setupFromElsewhere(t, h, h.Access.NewSetupToken()); code != http.StatusOK {
		t.Fatalf("setup: %d", code)
	}
	if v := version("192.168.1.20"); v.SetupNeeded || v.SetupTokenNeeded {
		t.Fatalf("after setup: %+v", v)
	}
}

// In Local mode a password sign-in from another device is refused, so the
// browser that set the server up with the token must be signed in by setup
// itself, with a CSRF value for its changes.
func TestLocalSetupWithTheTokenSignsThatBrowserIn(t *testing.T) {
	h := localHarness(t)
	code, cookies := setupFromElsewhere(t, h, h.Access.NewSetupToken())
	session, csrf := cookies[httpapi.CookieName], cookies["cadenza_csrf"]
	if code != http.StatusOK || session == nil || session.Value == "" || csrf == nil || csrf.Value == "" {
		t.Fatalf("setup: %d, cookies %v", code, cookies)
	}
	// The session reads, and a change with its CSRF value goes through.
	req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/retention", bytes.NewBufferString(`{"archived_days":30}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Cadenza-CSRF", csrf.Value)
	req.AddCookie(session)
	req.AddCookie(csrf)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("a change from the new session: %d", res.StatusCode)
	}
	// The password still signs in only on the server's own computer.
	login, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/auth/login", bytes.NewBufferString(`{"password":"correct horse battery"}`))
	login.Header.Set("Content-Type", "application/json")
	login.Header.Set("X-Forwarded-For", "192.168.1.20")
	res, err = http.DefaultClient.Do(login)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("Local mode password from another device: %d", res.StatusCode)
	}
}

func TestTheSetupTokenWorksOnce(t *testing.T) {
	h := localHarness(t)
	token := h.Access.NewSetupToken()
	if code, _ := setupFromElsewhere(t, h, token); code != http.StatusOK {
		t.Fatalf("first setup: %d", code)
	}
	if code, cookies := setupFromElsewhere(t, h, token); code != http.StatusForbidden || cookies[httpapi.CookieName] != nil {
		t.Fatalf("the token again: %d, cookies %v", code, cookies)
	}
}

// localHarness is the API with sign-in in Local mode.
func localHarness(t *testing.T) *harness {
	t.Helper()
	e := testkit.New(t)
	local := access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Gate: e.Accounts,
		Invites: e.Accounts, Local: func() bool { return true }})
	return harnessFor(t, e, func(d *httpapi.Deps) { d.Signin = local })
}
