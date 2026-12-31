package httpapi_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The apps send one setting only to a server that names the feature; an
// older app still saves all of them with the old calls.
func TestOneSettingOverHTTP(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	if !slices.Contains(spec.ServerFeatures(), spec.FeatureOneSetting) {
		t.Fatal("the server doesn't name one-setting")
	}
	var st spec.SigninSettings
	h.mustCall(t, "POST", "/api/v1/auth/settings", owner, spec.SigninSettings{Passkey: true, EmailLink: false, Password: false}, nil)
	h.mustCall(t, "POST", "/api/v1/auth/settings/change", owner, map[string]any{"password": true}, &st)
	if !st.Passkey || st.EmailLink || !st.Password {
		t.Fatalf("sign-in settings = %+v", st)
	}

	var n spec.NotificationSettings
	h.mustCall(t, "GET", "/api/v1/notifications/settings", owner, nil, &n)
	n.Publish = false
	h.mustCall(t, "POST", "/api/v1/notifications/settings", owner, n, nil)
	h.mustCall(t, "POST", "/api/v1/notifications/settings/change", owner, map[string]any{"review": false, "quiet": map[string]any{"on": true}}, &n)
	if n.Publish || n.Review || !n.Question || !n.Quiet.On || n.Quiet.Start != "22:00" {
		t.Fatalf("notification settings = %+v", n)
	}
	if code, _ := h.call(t, "POST", "/api/v1/notifications/settings/change", owner, map[string]any{"quiet": map[string]any{"end": "22:00"}}, nil); code != 400 {
		t.Fatalf("quiet hours without a length: %d", code)
	}
}

// Two admins had the company SSO form open. Each saves what they edited: both
// changes stay, of the same field the later one, and the secret is kept
// without ever being told.
func TestOneSSOSettingOverHTTP(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	const change = "/api/v1/auth/settings/change"
	whole := map[string]any{"on": true, "name": "Acme", "issuer": "https://id.acme.dev", "client_id": "c", "client_secret": "s3cret",
		"domains": []string{"acme.dev", "acme.com"}, "group": "staff", "admin_group": "admins"}
	save := func(field string, v map[string]any) spec.SSOSettings {
		t.Helper()
		var st spec.SigninSettings
		h.mustCall(t, "POST", change, owner, map[string]any{field: v}, &st)
		if st.SSO.ClientSecret != "" {
			t.Fatal("the answer tells the client secret")
		}
		return *st.SSO
	}
	want := save("sso", whole)
	for _, step := range []struct {
		change map[string]any
		want   func()
	}{
		{map[string]any{"domains": []string{"acme.com"}}, func() { want.Domains = []string{"acme.com"} }},
		{map[string]any{"name": "Acme SSO"}, func() { want.Name = "Acme SSO" }},
		{map[string]any{"name": "Acme Inc"}, func() { want.Name = "Acme Inc" }},
		{map[string]any{"group": "", "admin_group": "bosses"}, func() { want.Group, want.AdminGroup = "", "bosses" }},
		{map[string]any{"domains": []string{}}, func() { want.Domains = nil }},
		{map[string]any{"on": false}, func() { want.On = false }},
		{map[string]any{"name": "Acme"}, func() { want.Name = "Acme" }}, // from a form opened while it was on
		{map[string]any{"on": true}, func() { want.On = true }},         // only possible with the secret still there
		{map[string]any{}, func() {}},
	} {
		step.want()
		if got := save("sso_change", step.change); !reflect.DeepEqual(got, want) {
			t.Fatalf("after %v: %+v, want %+v", step.change, got, want)
		}
	}

	// An older web app sends all of it: what it leaves out is emptied.
	want = spec.SSOSettings{On: true, Name: "Old", Issuer: "https://id.acme.dev", ClientID: "c"}
	if got := save("sso", map[string]any{"on": true, "name": "Old", "issuer": "https://id.acme.dev", "client_id": "c"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("all at once: %+v, want %+v", got, want)
	}
	if code, _ := h.call(t, "POST", change, owner, map[string]any{"home_password": true, "sso_change": map[string]any{"name": "x"}}, nil); code != 400 {
		t.Fatalf("home network sign-in together with company SSO: %d", code)
	}
}

// The client ID and the secret belong to their issuer: a change to another one
// needs both, and a refused change leaves everything as it was.
func TestAnotherSSOIssuerNeedsItsOwnClient(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	const change = "/api/v1/auth/settings/change"
	h.mustCall(t, "POST", change, owner, map[string]any{"sso": map[string]any{"on": true, "name": "Acme", "issuer": "https://id.acme.dev",
		"client_id": "c", "client_secret": "s"}}, nil)
	const other = "https://login.acme.dev"
	for _, step := range []struct {
		change map[string]any
		code   int
		issuer string
	}{
		{map[string]any{"issuer": other}, 400, "https://id.acme.dev"},
		{map[string]any{"issuer": other, "client_id": "c2"}, 400, "https://id.acme.dev"},
		{map[string]any{"issuer": other, "client_secret": "s2"}, 400, "https://id.acme.dev"},
		{map[string]any{"issuer": "https://id.acme.dev/", "client_id": "c1"}, 200, "https://id.acme.dev"},
		{map[string]any{"issuer": other, "client_id": "c2", "client_secret": "s2"}, 200, other},
	} {
		if code, _ := h.call(t, "POST", change, owner, map[string]any{"sso_change": step.change}, nil); code != step.code {
			t.Errorf("%v: %d, want %d", step.change, code, step.code)
		}
		var st spec.SigninSettings
		h.mustCall(t, "GET", "/api/v1/auth/settings", owner, nil, &st)
		if st.SSO.Issuer != step.issuer {
			t.Errorf("after %v: issuer %s", step.change, st.SSO.Issuer)
		}
	}
}
