package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A page that can't read its cookies, as in Safari at a bare IPv6 address, takes the value its changes carry from
// /api/v1/me. It belongs to that session alone, and another site can neither read the answer nor use the value.
func TestAPageLearnsTheValueOfItsOwnSession(t *testing.T) {
	b := newBrowser(t)
	signIn := func() string {
		t.Helper()
		if res := b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, nil); res.StatusCode != 200 {
			t.Fatalf("login: %d", res.StatusCode)
		}
		var me spec.Me
		if err := json.NewDecoder(b.do(t, "GET", "/api/v1/me", nil, nil).Body).Decode(&me); err != nil {
			t.Fatal(err)
		}
		if me.CSRF == "" || me.CSRF != b.cookie("__Host-cadenza_csrf").Value {
			t.Fatalf("me says %q, the cookie %q", me.CSRF, b.cookie("__Host-cadenza_csrf").Value)
		}
		return me.CSRF
	}
	change := func(headers map[string]string) int {
		t.Helper()
		return b.do(t, "POST", "/api/v1/auth/recovery-codes", nil, headers).StatusCode
	}
	before, now := signIn(), signIn()
	if before == now {
		t.Fatal("two sessions have the same value")
	}
	if code := change(map[string]string{httpapi.HeaderCSRF: before}); code != http.StatusForbidden {
		t.Fatalf("the value of an earlier session: %d", code)
	}
	if code := change(map[string]string{httpapi.HeaderCSRF: now, "Sec-Fetch-Site": "cross-site"}); code != http.StatusForbidden {
		t.Fatalf("the value from another site: %d", code)
	}
	if code := change(map[string]string{httpapi.HeaderCSRF: now}); code != 200 {
		t.Fatalf("the value of this session: %d", code)
	}

	const other = "https://other.example.com"
	read := b.do(t, "GET", "/api/v1/me", nil, map[string]string{"Origin": other, "Sec-Fetch-Site": "cross-site"})
	if o := read.Header.Get("Access-Control-Allow-Origin"); o != "" {
		t.Fatalf("another site may read the answer: %q", o)
	}
	noCookie, err := (&http.Client{Transport: b.client.Transport}).Get(b.srv.URL + "/api/v1/me")
	if err != nil {
		t.Fatal(err)
	}
	noCookie.Body.Close()
	if noCookie.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without the session's cookie: %d", noCookie.StatusCode)
	}
}

// A browser that signed out while the server was away tells it later, with the value of the session it meant.
// When somebody else has signed in there since, the server refuses, and their session stays.
func TestASignOutForAnEarlierSessionLeavesThisOne(t *testing.T) {
	b := newBrowser(t)
	signIn := func() string {
		t.Helper()
		if res := b.do(t, "POST", "/api/v1/auth/login", spec.LoginInput{Password: "correct horse battery"}, nil); res.StatusCode != 200 {
			t.Fatalf("login: %d", res.StatusCode)
		}
		return b.cookie("__Host-cadenza_csrf").Value
	}
	signOut := func(value string) int {
		t.Helper()
		return b.do(t, "POST", "/api/v1/auth/logout", nil, map[string]string{httpapi.HeaderCSRF: value}).StatusCode
	}
	me := func() int {
		t.Helper()
		return b.do(t, "GET", "/api/v1/me", nil, nil).StatusCode
	}
	before, now := signIn(), signIn()
	if code := signOut(before); code != http.StatusForbidden {
		t.Fatalf("a sign-out for the earlier session: %d", code)
	}
	if code := me(); code != 200 {
		t.Fatalf("after it, the session of now: %d", code)
	}
	if code := signOut(now); code != 200 {
		t.Fatalf("a sign-out for this session: %d", code)
	}
	if code := me(); code != http.StatusUnauthorized {
		t.Fatalf("after it: %d", code)
	}
}
