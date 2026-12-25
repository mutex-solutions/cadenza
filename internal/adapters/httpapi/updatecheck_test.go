package httpapi_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

type noUpdates struct{}

func (noUpdates) Ask(context.Context, string, string) (string, string) { return "ok", "" }
func (noUpdates) Request(string, string) []string                      { return []string{"GET https://updates.example"} }

// updateCheckServer runs 0.4.0 with the check on, or asking an admin first.
func updateCheckServer(t *testing.T, e *testkit.Env, asks bool) (*harness, string) {
	t.Helper()
	_, tok := e.Owner(t)
	accounts := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock, Updates: noUpdates{},
		Config: account.Config{UpdateCheck: account.UpdateCheckOn, UpdateCheckAsks: asks}})
	return harnessFor(t, e, func(d *httpapi.Deps) { d.Accounts, d.Version = accounts, "0.4.0" }), tok
}

// Admins see a newer version with its release page, and nothing for the
// version the server runs, an older one, or once the check is off.
func TestUpdateCheckNamesANewerVersion(t *testing.T) {
	e := testkit.New(t)
	h, tok := updateCheckServer(t, e, false)
	const page = "https://github.com/mutex-solutions/cadenza/releases/tag/v"
	for latest, want := range map[string]string{"0.4.1": "0.4.1", "0.4.0": "", "0.3.9": "", "": ""} {
		must(t, e.Store.Settings().SetSetting(context.Background(), "update_check", `{"id":"x","latest":"`+latest+`","last_result":"ok","last_at":5}`))
		var out spec.UpdateCheck
		if code, body := h.call(t, "GET", "/api/v1/admin/update-check", tok, nil, &out); code != http.StatusOK {
			t.Fatalf("%d %+v", code, body)
		}
		if out.State != spec.UpdateCheckOn || out.NewVersion != want || (out.NewVersionURL == page+want) != (want != "") ||
			len(out.Request) != 1 || out.LastAt != 5 {
			t.Errorf("latest %q: %+v", latest, out)
		}
	}
	must(t, e.Store.Settings().SetSetting(context.Background(), "update_check", `{"id":"x","latest":"9.0.0"}`))
	var out spec.UpdateCheck
	if code, body := h.call(t, "POST", "/api/v1/admin/update-check", tok, spec.UpdateCheckInput{On: false}, &out); code != http.StatusOK {
		t.Fatalf("%d %+v", code, body)
	}
	if out.State != spec.UpdateCheckOff || out.NewVersion != "" {
		t.Errorf("switched off: %+v", out)
	}
}

// Before the first request, admins see when it is due.
func TestUpdateCheckNamesItsFirstRequest(t *testing.T) {
	e := testkit.New(t)
	h, tok := updateCheckServer(t, e, false)
	must(t, e.Store.Settings().SetSetting(context.Background(), "update_check_wait", `{"armed_at":7,"seen_at":7}`))
	var out spec.UpdateCheck
	if code, body := h.call(t, "GET", "/api/v1/admin/update-check", tok, nil, &out); code != http.StatusOK {
		t.Fatalf("%d %+v", code, body)
	}
	if out.State != spec.UpdateCheckOn || out.FirstAt != 7+24*60*60*1000 || out.LastAt != 0 {
		t.Errorf("%+v", out)
	}
}

// A server that is off by default says that it needs an answer, and takes it.
func TestUpdateCheckNeedsAnAnswer(t *testing.T) {
	e := testkit.New(t)
	h, tok := updateCheckServer(t, e, true)
	for _, c := range []struct {
		method, state string
		in            any
	}{{"GET", spec.UpdateCheckAsk, nil}, {"POST", spec.UpdateCheckOff, spec.UpdateCheckInput{On: false}}, {"POST", spec.UpdateCheckOn, spec.UpdateCheckInput{On: true}}} {
		var out spec.UpdateCheck
		if code, body := h.call(t, c.method, "/api/v1/admin/update-check", tok, c.in, &out); code != http.StatusOK || out.State != c.state ||
			(out.FirstAt > 0) != (c.state == spec.UpdateCheckOn) {
			t.Errorf("%s: %d %+v %+v, want %s", c.method, code, body, out, c.state)
		}
	}
}

// A body that doesn't say on or off changes nothing.
func TestUpdateCheckNeedsOnOrOff(t *testing.T) {
	e := testkit.New(t)
	h, tok := updateCheckServer(t, e, false)
	for _, in := range []any{map[string]any{}, map[string]any{"on": nil}, map[string]any{"off": true}, map[string]any{"on": "yes"}} {
		if code, body := h.call(t, "POST", "/api/v1/admin/update-check", tok, in, nil); code != http.StatusBadRequest && code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %+v", in, code, body)
		}
		var out spec.UpdateCheck
		if code, body := h.call(t, "GET", "/api/v1/admin/update-check", tok, nil, &out); code != http.StatusOK || out.State != spec.UpdateCheckOn {
			t.Fatalf("after %v: %d %+v %+v", in, code, body, out)
		}
	}
}
