package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Connecting a new phone or browser with a code, over HTTP in Public mode.

const (
	phoneInstall   = "install-phone-aaaaaaaa"
	browserInstall = "install-browser-bbbbbb"
)

// askDevice is a new device asking to connect, with no credentials.
func (h *harness) askDevice(t *testing.T, name, install, kind string) spec.DeviceRequestOutput {
	t.Helper()
	var out spec.DeviceRequestOutput
	in := spec.DeviceRequestInput{Name: name, InstallID: install, Kind: kind}
	if code, e := h.call(t, "POST", "/api/v1/trusted-devices/requests", "", in, &out); code != http.StatusCreated {
		t.Fatalf("ask: %d %+v", code, e)
	}
	return out
}

// pollDevice is the new device asking whether it was approved; it returns the
// answer and the session cookie the server set, if any.
func (h *harness) pollDevice(t *testing.T, req spec.DeviceRequestOutput) (spec.DevicePollOutput, *http.Cookie) {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"secret": req.Secret})
	res, err := http.Post(h.srv.URL+"/api/v1/trusted-devices/requests/"+req.RequestID+"/poll", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("poll: %d", res.StatusCode)
	}
	var out spec.DevicePollOutput
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out, cookieNamed(res, httpapi.CookieName)
}

func TestMemberApprovesTheirPhoneByCode(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	ana, anaTok := h.Member(t, "ana@example.com", "member")
	req := h.askDevice(t, "Fold", phoneInstall, "phone")
	h.lookUpDevice(t, req, owner, anaTok)
	if poll, _ := h.pollDevice(t, req); poll.Status != spec.DevicePending || poll.Token != "" {
		t.Fatalf("before approval: %+v", poll)
	}
	h.mustCall(t, "POST", "/api/v1/trusted-devices/approve", anaTok, spec.DeviceCodeInput{Code: req.Code}, nil)
	if code, _ := h.call(t, "POST", "/api/v1/trusted-devices/approve", owner, spec.DeviceCodeInput{Code: req.Code}, nil); code != http.StatusNotFound {
		t.Fatalf("a code works once: %d", code)
	}

	poll, cookie := h.pollDevice(t, req)
	if poll.Status != spec.DeviceApproved || cookie != nil ||
		!strings.HasPrefix(poll.Token, accessdomain.PrefixAppAccess) || !strings.HasPrefix(poll.RefreshToken, accessdomain.PrefixRefresh) {
		t.Fatalf("the phone's sign-in: status %q cookie %t", poll.Status, cookie != nil)
	}
	var me spec.Me
	h.mustCall(t, "GET", "/api/v1/me", poll.Token, nil, &me)
	if me.OwnerID != string(ana) {
		t.Fatalf("the phone is in %q's account, want %q", me.OwnerID, ana)
	}
	if code, _ := h.call(t, "POST", "/api/v1/trusted-devices/requests/"+req.RequestID+"/poll", "", spec.DevicePollInput{Secret: req.Secret}, nil); code != http.StatusConflict {
		t.Fatalf("the sign-in is handed over once: %d", code)
	}
}

// lookUpDevice checks who finds a waiting device: nobody from a list, nobody
// without a sign-in, and a member by the code, in either case.
func (h *harness) lookUpDevice(t *testing.T, req spec.DeviceRequestOutput, admin, member string) {
	t.Helper()
	var list spec.PendingDeviceList
	h.mustCall(t, "GET", "/api/v1/trusted-devices/requests", admin, nil, &list)
	if len(list.Requests) != 0 {
		t.Fatalf("an admin is shown no list of other people's devices: %+v", list)
	}
	if code, _ := h.call(t, "POST", "/api/v1/trusted-devices/lookup", "", spec.DeviceCodeInput{Code: req.Code}, nil); code != http.StatusUnauthorized {
		t.Fatalf("lookup without a sign-in: %d", code)
	}
	var seen spec.PendingDevice
	h.mustCall(t, "POST", "/api/v1/trusted-devices/lookup", member, spec.DeviceCodeInput{Code: strings.ToLower(req.Code)}, &seen)
	if seen.Name != "Fold" || seen.Kind != "phone" || seen.Code != req.Code || seen.Where == "" || seen.Expires != req.Expires {
		t.Fatalf("lookup: %+v", seen)
	}
}

func TestApprovedBrowserGetsTheSessionCookie(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	req := h.askDevice(t, "Firefox on Linux", browserInstall, "")
	h.mustCall(t, "POST", "/api/v1/trusted-devices/approve", owner, spec.DeviceCodeInput{Code: req.Code}, nil)
	poll, cookie := h.pollDevice(t, req)
	if poll.Status != spec.DeviceApproved || poll.RefreshToken != "" || cookie == nil || !cookie.HttpOnly {
		t.Fatalf("the browser's sign-in: status %q refresh %t cookie %+v", poll.Status, poll.RefreshToken != "", cookie)
	}
	r, _ := http.NewRequest("GET", h.srv.URL+"/api/v1/me", nil)
	r.AddCookie(cookie)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("the cookie signs the browser in: %d", res.StatusCode)
	}
}

func TestNewDeviceBacksOutOrIsDenied(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	code := func(c string) spec.DeviceCodeInput { return spec.DeviceCodeInput{Code: c} }

	gone := h.askDevice(t, "Fold", phoneInstall, "phone")
	path := "/api/v1/trusted-devices/requests/" + gone.RequestID + "/cancel"
	if status, _ := h.call(t, "POST", path, "", spec.DevicePollInput{Secret: "not the secret"}, nil); status != http.StatusForbidden {
		t.Fatalf("cancel with the wrong secret: %d", status)
	}
	h.mustCall(t, "POST", path, "", spec.DevicePollInput{Secret: gone.Secret}, nil)
	if status, _ := h.call(t, "POST", "/api/v1/trusted-devices/approve", owner, code(gone.Code), nil); status != http.StatusNotFound {
		t.Fatalf("a cancelled request was approved: %d", status)
	}

	// Asking again from the same install leaves one request to approve.
	first := h.askDevice(t, "Fold", phoneInstall, "phone")
	second := h.askDevice(t, "Fold", phoneInstall, "phone")
	if status, _ := h.call(t, "POST", "/api/v1/trusted-devices/lookup", owner, code(first.Code), nil); status != http.StatusNotFound {
		t.Fatalf("the replaced request is still there: %d", status)
	}
	h.mustCall(t, "POST", "/api/v1/trusted-devices/deny", owner, code(second.Code), nil)
	if poll, cookie := h.pollDevice(t, second); poll.Status != spec.DeviceDenied || poll.Token != "" || cookie != nil {
		t.Fatalf("after deny: %+v", poll)
	}
}

func TestWrongDeviceCodesAreLimited(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	req := h.askDevice(t, "Fold", phoneInstall, "phone")
	var last int
	for range 25 {
		last, _ = h.call(t, "POST", "/api/v1/trusted-devices/lookup", owner, spec.DeviceCodeInput{Code: "AAA-AAA"}, nil)
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("guessing codes is slowed down: %d", last)
	}
	if status, _ := h.call(t, "POST", "/api/v1/trusted-devices/approve", owner, spec.DeviceCodeInput{Code: req.Code}, nil); status != http.StatusTooManyRequests {
		t.Fatalf("the real code right after the guesses: %d", status)
	}
}

// A browser approved by code gets the account, but not a say in how it signs
// in or is recovered, and can't sign the person out of their other devices.
func TestApprovedByCodeCantChangeSecurity(t *testing.T) {
	h := newHarness(t)
	h.Public(t)
	_, anaTok := h.Member(t, "ana@example.com", "member")
	req := h.askDevice(t, "Firefox", browserInstall, "browser")
	h.mustCall(t, "POST", "/api/v1/trusted-devices/approve", anaTok, spec.DeviceCodeInput{Code: req.Code}, nil)
	poll, _ := h.pollDevice(t, req)
	if poll.Account != "ana@example.com" {
		t.Fatalf("the new browser is told it joined %q", poll.Account)
	}
	for _, r := range []struct {
		method, path string
		in           any
	}{
		{"POST", "/api/v1/auth/passkeys/start", spec.PasskeyStartInput{Name: "Mine"}},
		{"POST", "/api/v1/auth/passkeys/finish", spec.CeremonyInput{CeremonyID: "x"}},
		{"DELETE", "/api/v1/auth/passkeys/pk_1", nil},
		{"POST", "/api/v1/auth/recovery-codes", nil},
		{"POST", "/api/v1/auth/email-address", spec.EmailAddressInput{Email: "mallory@example.com"}},
		{"POST", "/api/v1/auth/devices/end-others", nil},
	} {
		if code, e := h.call(t, r.method, r.path, poll.Token, r.in, nil); code != http.StatusForbidden {
			t.Errorf("%s %s from a browser approved by code: %d %+v", r.method, r.path, code, e)
		}
	}
	var list spec.SigninDeviceList
	h.mustCall(t, "GET", "/api/v1/auth/devices", anaTok, nil, &list)
	if len(list.Devices) != 2 {
		t.Fatalf("ana's clients: %+v", list.Devices)
	}
	for _, d := range list.Devices {
		if (d.Name == "Firefox") != (d.ApprovedBy != "") {
			t.Fatalf("%s approved by %q", d.Name, d.ApprovedBy)
		}
	}
}
