package httpapi_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Connecting by code, with no pasted keys: Home asks the Public server,
// Ana confirms the same code there, and Home ends up publishing to her
// account with a key nobody saw.
func TestConnectBySourceCodeOverHTTP(t *testing.T) {
	w := newWorld(t)
	var start spec.ConnectionStart
	w.home.mustCall(t, "POST", "/api/v1/connections", w.owner, spec.ConnectionStartInput{URL: w.host.srv.URL}, &start)
	if start.Code == "" || start.Status != "pending" || start.ConfirmURL == "" {
		t.Fatalf("start: %+v", start)
	}
	var pending spec.PendingConnection
	w.host.mustCall(t, "GET", "/api/v1/connections/pending/"+start.Code, w.ana, nil, &pending)
	if pending.Name == "" {
		t.Fatalf("pending: %+v", pending)
	}
	var still spec.ConnectionStart
	w.home.mustCall(t, "GET", "/api/v1/connections/"+start.ID, w.owner, nil, &still)
	if still.Status != "pending" {
		t.Fatalf("before confirming: %+v", still)
	}
	var ok spec.ConnectionApproved
	w.host.mustCall(t, "POST", "/api/v1/connections/approve", w.ana, spec.ConnectionCodeInput{Code: start.Code}, &ok)
	var done spec.ConnectionStart
	w.home.mustCall(t, "GET", "/api/v1/connections/"+start.ID, w.owner, nil, &done)
	if done.Status != "connected" || done.HostID == "" {
		t.Fatalf("after confirming: %+v", done)
	}
	// The new connection publishes: a copy lands on Ana's account.
	var pub spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: done.HostID}, &pub)
	if pub.ID == "" || pub.HostID != done.HostID {
		t.Fatalf("publish through the connection: %+v", pub)
	}
	// A code works once.
	if code, _ := w.host.call(t, "POST", "/api/v1/connections/approve", w.ana, spec.ConnectionCodeInput{Code: start.Code}, nil); code != 404 {
		t.Fatalf("second approve: %d", code)
	}
}

// A server can't connect to itself, by any of its addresses: no code is
// shown, and nothing is left waiting.
func TestConnectToItselfIsRefused(t *testing.T) {
	w := newWorld(t)
	code, body := w.host.call(t, "POST", "/api/v1/connections", w.ana, spec.ConnectionStartInput{URL: w.host.srv.URL}, nil)
	if code != 400 || !strings.Contains(body.Message, "that's this server") {
		t.Fatalf("connect to itself: %d %+v", code, body)
	}
}

// Settings sync over HTTP: a client sends its appearance, notification
// choices or sources and gets the merged document back; a newer value from
// another client wins.
func TestSettingsSyncOverHTTP(t *testing.T) {
	w := newWorld(t)
	var out spec.SyncedSettings
	w.host.mustCall(t, "POST", "/api/v1/settings-sync/appearance", w.ana,
		spec.SyncedSettings{Settings: map[string]spec.SyncedSetting{"theme": {V: []byte(`"dark"`), T: 2, By: "phone"}}}, &out)
	w.host.mustCall(t, "POST", "/api/v1/settings-sync/appearance", w.ana,
		spec.SyncedSettings{Settings: map[string]spec.SyncedSetting{"theme": {V: []byte(`"light"`), T: 1, By: "laptop"}}}, &out)
	var got spec.SyncedSettings
	w.host.mustCall(t, "GET", "/api/v1/settings-sync/appearance", w.ana, nil, &got)
	if string(got.Settings["theme"].V) != `"dark"` {
		t.Fatalf("synced: %+v", got)
	}
	// Notification choices and removed sources (tombstones) sync the same way.
	w.host.mustCall(t, "POST", "/api/v1/settings-sync/notifications", w.ana,
		spec.SyncedSettings{Settings: map[string]spec.SyncedSetting{"question": {V: []byte(`false`), T: 3, By: "phone"}}}, &out)
	w.host.mustCall(t, "POST", "/api/v1/settings-sync/sources", w.ana,
		spec.SyncedSettings{Settings: map[string]spec.SyncedSetting{"acme.example": {V: []byte(`{"removed":true}`), T: 3, By: "phone"}}}, &out)
	w.host.mustCall(t, "GET", "/api/v1/settings-sync/sources", w.ana, nil, &got)
	if string(got.Settings["acme.example"].V) != `{"removed":true}` {
		t.Fatalf("sources: %+v", got)
	}
	w.host.mustCall(t, "GET", "/api/v1/settings-sync/notifications", w.ana, nil, &got)
	if string(got.Settings["question"].V) != `false` {
		t.Fatalf("notifications: %+v", got)
	}
	if code, _ := w.host.call(t, "GET", "/api/v1/settings-sync/tokens", w.ana, nil, nil); code != 400 {
		t.Fatalf("unknown category: %d", code)
	}
}

// Someone who only uses a Public server makes public links on it: the
// server becomes their share host once; a Local server refuses.
func TestPublicLinkOnThisServer(t *testing.T) {
	w := newWorld(t)
	var h, again spec.ShareHost
	w.host.mustCall(t, "POST", "/api/v1/share-hosts/here", w.ana, nil, &h)
	w.host.mustCall(t, "POST", "/api/v1/share-hosts/here", w.ana, nil, &again)
	if h.ID == "" || again.ID != h.ID || !h.Publishes {
		t.Fatalf("here: %+v then %+v", h, again)
	}
	if code, _ := w.home.call(t, "POST", "/api/v1/share-hosts/here", w.owner, nil, nil); code != 409 {
		t.Fatalf("a Local server must refuse: %d", code)
	}
}

// Wrong connection codes are limited: guessing someone
// else's waiting code is refused long before it could succeed.
func TestConnectionCodesCannotBeGuessed(t *testing.T) {
	w := newWorld(t)
	limited := false
	for i := 0; i < 40 && !limited; i++ {
		code, _ := w.host.call(t, "POST", "/api/v1/connections/approve", w.ana, spec.ConnectionCodeInput{Code: "ZZZ-ZZZ"}, nil)
		switch code {
		case 404:
		case 429:
			limited = true
		default:
			t.Fatalf("wrong code answered %d", code)
		}
	}
	if !limited {
		t.Fatal("40 wrong codes in a row were never limited")
	}
}
