package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func TestHomePassword(t *testing.T) {
	e := testkit.New(t)
	_, token := e.Owner(t)
	h := harnessFor(t, e, func(d *httpapi.Deps) {
		d.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("10.0.0.1/32")}
		d.Signin = access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus, Local: func() bool { return true }})
	})
	const change = "/api/v1/auth/settings/change"
	const docker = "172.17.0.1"
	const correct = "correct horse battery"
	set := func(on bool, password string, want int) {
		t.Helper()
		var out map[string]any
		status, err := h.call(t, "POST", change, token, map[string]any{"home_password": on, "current_password": password}, &out)
		if status != want || status == 200 && out["home_password"] != on {
			t.Fatalf("change home password: %d %s, want %d", status, err.Message, want)
		}
	}
	login := homeLogin(t, h)
	login(docker, "", "", correct, 403)
	// A 401 on an authenticated call would sign both apps out.
	set(true, "wrong", 400)
	set(true, correct, 200)
	h.mustCall(t, "POST", "/api/v1/auth/settings", token, map[string]bool{"passkey": true}, nil)
	for _, ip := range []string{docker, "192.168.1.4", "fd00::4"} {
		login(ip, "", "", correct, 200)
	}
	for _, ip := range []string{"203.0.113.7", "2001:db8::5", "10.0.0.1"} {
		login(ip, "", "", correct, 403)
	}
	for _, header := range []string{"X-Forwarded-For", "Forwarded", "X-Real-IP", "X-Forwarded-Proto", "Via", "CF-Connecting-IP"} {
		login(docker, header, "10.0.0.2", correct, 403)
	}
	for _, v := range []string{"", "unknown", "10.0.0.2, 10.0.0.3", "198.51.100.1", "10.0.0.1"} {
		login("10.0.0.1", "X-Forwarded-For", v, correct, 403)
	}
	login("10.0.0.1", "X-Forwarded-For", "10.0.0.2", correct, 200)
	set(false, "", 400)
	set(false, correct, 200)
	login(docker, "", "", correct, 403)
	set(true, correct, 200)
	for range 3 {
		login("10.1.1.2", "", "", "bad", 401)
	}
	login("10.1.1.2", "", "", correct, 429)
	for i := range 6 {
		login(fmt.Sprintf("10.1.2.%d", i+1), "", "", "bad", 401)
	}
	login("10.1.3.1", "", "", correct, 429)
	// A shared Docker address is not exempt because it signed in earlier.
	login(docker, "", "", correct, 429)
}

func TestHomePasswordOverride(t *testing.T) {
	e := testkit.New(t)
	_, token := e.Owner(t)
	on, off := true, false
	for _, tc := range []struct {
		name          string
		override      *bool
		blocked, want bool
	}{
		{"locked on", &on, false, true},
		{"locked off", &off, false, false},
		{"address changed", nil, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A previous owner choice must never override today's configuration.
			stored := fmt.Appendf(nil, `{"home_password":%t}`, !tc.want)
			if err := e.Store.Access().SaveSigninSettings(t.Context(), stored, e.Clock.Now()); err != nil {
				t.Fatal(err)
			}
			h := harnessFor(t, e, func(d *httpapi.Deps) {
				d.Signin = access.NewSignin(access.SigninDeps{Store: e.Store.Access(), Clock: e.Clock, Pub: e.Bus,
					Local: func() bool { return true }, HomePassword: tc.override, HomePasswordBlocked: tc.blocked})
			})
			var out map[string]any
			h.mustCall(t, "GET", "/api/v1/auth/settings", token, nil, &out)
			if out["home_password"] != tc.want || tc.override != nil && out["home_password_locked"] != true || tc.blocked && out["home_password_blocked"] != true {
				t.Fatal("wrong switch state")
			}
			if status, _ := h.call(t, "POST", "/api/v1/auth/settings/change", token, map[string]any{"home_password": !tc.want, "current_password": "correct horse battery"}, nil); status != 403 {
				t.Fatalf("change: %d", status)
			}
			if !tc.want {
				return
			}
			for _, header := range []string{"X-Originating-IP", "X-ProxyUser-IP", "CloudFront-Viewer-Address", "X-Forwarded-Host"} {
				r := httptest.NewRequest("GET", "/api/v1/auth/methods", nil)
				r.RemoteAddr = "127.0.0.1:5432"
				r.Header.Set(header, "10.0.0.2")
				w := httptest.NewRecorder()
				h.API.ServeHTTP(w, r)
				var m struct{ Password bool }
				if json.Unmarshal(w.Body.Bytes(), &m) != nil || w.Code != 200 || m.Password {
					t.Errorf("%s: password offered", header)
				}
			}
		})
	}
}

func homeLogin(t *testing.T, h *harness) func(ip, header, value, password string, want int) {
	return func(ip, header, value, password string, want int) {
		t.Helper()
		for _, path := range []string{"methods", "login"} {
			method := "GET"
			if path == "login" {
				method = "POST"
			}
			r := httptest.NewRequest(method, "/api/v1/auth/"+path, strings.NewReader(fmt.Sprintf(`{"password":%q}`, password)))
			r.RemoteAddr = netip.AddrPortFrom(netip.MustParseAddr(ip), 1234).String()
			r.Header.Set("Content-Type", "application/json")
			if header != "" {
				r.Header.Set(header, value)
			}
			w := httptest.NewRecorder()
			h.API.ServeHTTP(w, r)
			if path == "methods" {
				var m struct{ Password bool }
				if json.Unmarshal(w.Body.Bytes(), &m) != nil || w.Code != 200 || m.Password != (want != 403) {
					t.Fatalf("%s %s methods: %s", ip, header, w.Body.String())
				}
			} else if w.Code != want {
				t.Fatalf("%s %s login: %d want %d", ip, header, w.Code, want)
			}
		}
	}
}
