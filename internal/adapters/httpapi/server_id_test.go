package httpapi_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestTheServersIDIsToldOnlyToWhoIsSignedIn(t *testing.T) {
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.ServerID = "its-own-id" })
	version := func(token string) string {
		t.Helper()
		var v spec.Version
		h.mustCall(t, "GET", "/api/v1/version", token, nil, &v)
		return v.ServerID
	}
	var login spec.LoginOutput
	h.mustCall(t, "POST", "/api/v1/auth/setup", "", spec.SetupInput{Password: "correct horse battery"}, &login)
	var me spec.Me
	h.mustCall(t, "GET", "/api/v1/me", login.Token, nil, &me)
	if me.ServerID != "its-own-id" {
		t.Errorf("me says %q", me.ServerID)
	}
	if got := version(login.Token); got != "its-own-id" {
		t.Errorf("version says %q to the owner", got)
	}
	if got := version(""); got != "" {
		t.Errorf("version says %q to somebody not signed in", got)
	}
	if got := version("cz_ws_nobody"); got != "" {
		t.Errorf("version says %q with a sign-in that is over", got)
	}
}
