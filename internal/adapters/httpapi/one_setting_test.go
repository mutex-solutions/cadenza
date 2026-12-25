package httpapi_test

import (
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
