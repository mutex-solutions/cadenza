package relaypush_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/relaypush"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/testkit/relaytest"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

var ctx = context.Background()

var handleKey = bytes.Repeat([]byte{7}, 32)

// world is a relay stand-in and a sender signed with a fixed key.
func world(t *testing.T) (*relaytest.Relay, *relaypush.Sender, *httptest.Server) {
	t.Helper()
	relay := relaytest.New(handleKey, time.Now)
	srv := httptest.NewServer(relay)
	t.Cleanup(srv.Close)
	s, err := relaypush.New(relaypush.Config{URL: srv.URL, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32))})
	if err != nil {
		t.Fatal(err)
	}
	return relay, s, srv
}

// register is what the app does: get a handle from the relay for this server.
func register(t *testing.T, srv *httptest.Server, server, token string) json.RawMessage {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"platform": "fcm", "token": token, "server": server})
	resp, err := http.Post(srv.URL+relaypush.PathHandles, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out relaypush.Token
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.Handle == "" {
		t.Fatalf("handle: %v", err)
	}
	tok, _ := json.Marshal(out)
	return tok
}

func TestSendCarriesKindIDAndBadgeOnly(t *testing.T) {
	relay, s, srv := world(t)
	tok := register(t, srv, s.ServerID(), "native-1")
	msg := notify.Message{Kind: notifydomain.KindQuestion, Title: "Claude Code · vm — launch codes?", Body: "secret body", ThreadID: "t_9",
		URL: "/a/t_9", Badge: 3, Data: map[string]string{"request": "ar_1"}}
	if _, err := s.Send(ctx, tok, msg); err != nil {
		t.Fatal(err)
	}
	d := relay.Delivered()
	if len(d) != 1 || d[0].Token != "native-1" || d[0].Kind != notifydomain.KindQuestion || d[0].ID != "t_9" || d[0].Badge != 3 || d[0].Server != s.ServerID() {
		t.Fatalf("delivered %+v", d)
	}
	var fields map[string]any
	if err := json.Unmarshal(d[0].Body, &fields); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != "badge,handle,id,kind,ts,v" {
		t.Fatalf("the push has exactly the protocol's fields, got %v", keys)
	}
	for _, text := range []string{"launch", "secret", "Claude", "/a/", "ar_1"} {
		if bytes.Contains(d[0].Body, []byte(text)) {
			t.Fatalf("the relay payload carries %q: %s", text, d[0].Body)
		}
	}
}

// When the owner lets notifications show more the push carries the title and body too, cut to
// the protocol's limit; nothing else of the message leaves the server.
func TestTitledSendCarriesTitleAndBody(t *testing.T) {
	relay, s, srv := world(t)
	tok := register(t, srv, s.ServerID(), "native-1")
	msg := notify.Message{Kind: notifydomain.KindQuestion, Title: "Claude Code · vm — Rename <billing> & keep?", Body: "Has a question for you.",
		ThreadID: "t_9", URL: "/a/t_9", Badge: 3, Data: map[string]string{"request": "ar_1"}, Titled: true}
	if _, err := s.Send(ctx, tok, msg); err != nil {
		t.Fatal(err)
	}
	d := relay.Delivered()
	if len(d) != 1 || d[0].Title != msg.Title || d[0].Text != msg.Body || bytes.Contains(d[0].Body, []byte("ar_1")) {
		t.Fatalf("delivered %+v", d)
	}
	long := strings.Repeat("é", relaypush.MaxTextBytes)
	if _, err := s.Send(ctx, tok, notify.Message{Kind: notifydomain.KindQuestion, Title: long, Body: "b", Titled: true}); err != nil {
		t.Fatal(err)
	}
	got := relay.Delivered()[1].Title
	if len(got) > relaypush.MaxTextBytes || !strings.HasSuffix(got, "…") || !strings.HasPrefix(long, strings.TrimSuffix(got, "…")) {
		t.Fatalf("a long title is cut at a whole character: %d bytes %q", len(got), got[len(got)-8:])
	}
	for _, start := range []string{"", "abc"} { // the limit falls inside a flag of eight bytes
		if _, err := s.Send(ctx, tok, notify.Message{Kind: notifydomain.KindQuestion, Title: start + strings.Repeat("🇻🇳", relaypush.MaxTextBytes), Body: "b", Titled: true}); err != nil {
			t.Fatal(err)
		}
		d := relay.Delivered()
		if got := d[len(d)-1].Title; (len(got)-len(start)-len("…"))%len("🇻🇳") != 0 {
			t.Errorf("a flag is cut in two: %+q", got[len(got)-12:])
		}
	}
}

// A handle past its expiry answers 410 Gone, even for its own server, so the
// server disables the device and the app registers a fresh handle.
func TestExpiredHandleIsGone(t *testing.T) {
	_, s, _ := world(t)
	now := time.Now().Unix()
	handle, err := relaytest.Seal(handleKey, relaytest.Sealed{Platform: "fcm", Token: "old", Server: s.ServerID(),
		Iat: now - 100, Exp: now - 1})
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := json.Marshal(relaypush.Token{Handle: handle})
	res, err := s.Send(ctx, tok, notify.Message{Kind: notifydomain.KindTest})
	if err != nil || !res.Gone {
		t.Fatalf("an expired handle must be gone: %+v %v", res, err)
	}
}

// Handles sealed before lifetimes existed work during the migration window
// and are gone after it.
func TestLegacyHandleWorksUntilCutoffThenIsGone(t *testing.T) {
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32))
	now := time.Unix(relaytest.LegacyHandleIssuedAt+100, 0)
	relay := relaytest.New(handleKey, func() time.Time { return now })
	srv := httptest.NewServer(relay)
	t.Cleanup(srv.Close)
	s, err := relaypush.New(relaypush.Config{URL: srv.URL, Key: key, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := relaytest.Seal(handleKey, relaytest.Sealed{Platform: "fcm", Token: "legacy", Server: s.ServerID()})
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := json.Marshal(relaypush.Token{Handle: handle})
	if _, err := s.Send(ctx, tok, notify.Message{Kind: notifydomain.KindTest}); err != nil {
		t.Fatalf("a legacy handle during the migration window: %v", err)
	}
	if d := relay.Delivered(); len(d) != 1 || d[0].Token != "legacy" {
		t.Fatalf("delivered %+v", d)
	}
	now = time.Unix(relaytest.LegacyHandleIssuedAt+relaypush.HandleTTLSeconds, 0)
	res, err := s.Send(ctx, tok, notify.Message{Kind: notifydomain.KindTest})
	if err != nil || !res.Gone {
		t.Fatalf("a legacy handle past the migration window must be gone: %+v %v", res, err)
	}
}

// An expired handle's 410 disables the device, so it stops being retried
// until the app registers a new one.
func TestExpiredHandleDisablesDevice(t *testing.T) {
	now := time.Now().Unix()
	relay := relaytest.New(handleKey, func() time.Time { return time.Unix(now, 0) })
	srv := httptest.NewServer(relay)
	t.Cleanup(srv.Close)
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{2}, 32))
	s, err := relaypush.New(relaypush.Config{URL: srv.URL, Key: key, Now: func() time.Time { return time.Unix(now, 0) }})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := relaytest.Seal(handleKey, relaytest.Sealed{Platform: "fcm", Token: "phone", Server: s.ServerID(),
		Iat: now - 200, Exp: now - 1})
	if err != nil {
		t.Fatal(err)
	}
	e := testkit.New(t)
	svc := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Senders: []notify.Sender{s}, Describe: e.Library, Counter: e.Library,
		Events: e.Store.Events(), Clock: e.Clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	owner, _ := e.Owner(t)
	tok, _ := json.Marshal(relaypush.Token{Handle: handle})
	if _, err := svc.Register(ctx, owner, "", notify.DeviceInput{Provider: relaypush.Provider, Token: tok}); err != nil {
		t.Fatal(err)
	}
	if sent, err := svc.Test(ctx, owner); err != nil || sent != 0 {
		t.Fatalf("test send to an expired handle: sent %d, err %v", sent, err)
	}
	if list, err := svc.Devices(ctx, owner); err != nil || len(list.Devices) != 0 {
		t.Fatalf("devices after 410 = %+v, %v; want the expired one disabled", list, err)
	}
}

// The relay accepts a token at the maximum length and the sender pushes the
// resulting maximum-length handle.
func TestMaxLengthTokenRoundTrip(t *testing.T) {
	relay, s, srv := world(t)
	token := strings.Repeat("t", relaypush.MaxTokenLength)
	tok := register(t, srv, s.ServerID(), token)
	var out relaypush.Token
	if err := json.Unmarshal(tok, &out); err != nil || len(out.Handle) > relaypush.MaxHandleLength {
		t.Fatalf("max token handle: %+v %v", out, err)
	}
	if _, err := s.Send(ctx, tok, notify.Message{Kind: notifydomain.KindTest}); err != nil {
		t.Fatal(err)
	}
	if d := relay.Delivered(); len(d) != 1 || d[0].Token != token {
		t.Fatalf("delivered %+v", d)
	}
}

// The sender refuses a handle over the shared maximum length.
func TestHandleLengthLimit(t *testing.T) {
	_, s, _ := world(t)
	tok, _ := json.Marshal(relaypush.Token{Handle: strings.Repeat("h", relaypush.MaxHandleLength+1)})
	if _, err := s.Send(ctx, tok, notify.Message{Kind: notifydomain.KindTest}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an over-long handle must be invalid: %v", err)
	}
}

// Device registration refuses a handle the sender would reject, so it is
// never stored and left failing on every send.
func TestRegistrationRefusesOverlongHandle(t *testing.T) {
	_, s, _ := world(t)
	e := testkit.New(t)
	svc := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Senders: []notify.Sender{s}, Describe: e.Library, Counter: e.Library,
		Events: e.Store.Events(), Clock: e.Clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	owner, _ := e.Owner(t)
	tok, _ := json.Marshal(relaypush.Token{Handle: strings.Repeat("h", relaypush.MaxHandleLength+1)})
	_, err := svc.Register(ctx, owner, "", notify.DeviceInput{Provider: relaypush.Provider, Token: tok})
	if !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("over-long handle registration: %v", err)
	}
	if list, err := svc.Devices(ctx, owner); err != nil || len(list.Devices) != 0 {
		t.Fatalf("the refused device must not be stored: %+v %v", list, err)
	}
}

func TestGoneAndForeignHandles(t *testing.T) {
	relay, s, srv := world(t)
	relay.Unregister("native-2")
	if res, err := s.Send(ctx, register(t, srv, s.ServerID(), "native-2"), notify.Message{Kind: notifydomain.KindTest}); err != nil || !res.Gone {
		t.Fatalf("an unregistered token is gone: %+v %v", res, err)
	}
	other := register(t, srv, "someone-else", "native-3")
	if _, err := s.Send(ctx, other, notify.Message{Kind: notifydomain.KindTest}); !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("a handle made for another server is refused: %v", err)
	} else if got := kernel.LogText(err); got != "push relay answered 403" {
		t.Fatalf("the log says %q of %v", got, err)
	}
	if _, err := s.Send(ctx, json.RawMessage(`"x"`), notify.Message{Kind: notifydomain.KindTest}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("bad token: %v", err)
	}
}

func TestRelayRefusesTextAndBadSignatures(t *testing.T) {
	_, s, srv := world(t)
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32))
	now := time.Now().Unix()
	handle, _ := relaytest.Seal(handleKey, relaytest.Sealed{Platform: "fcm", Token: "n", Server: s.ServerID(),
		Iat: now, Exp: now + relaypush.HandleTTLSeconds})
	post := func(body []byte, sig []byte) int {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+relaypush.PathPush, bytes.NewReader(body))
		req.Header.Set(relaypush.HeaderKey, b64(key.Public().(ed25519.PublicKey)))
		req.Header.Set(relaypush.HeaderSignature, b64(sig))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp.StatusCode
	}
	withText, _ := json.Marshal(map[string]any{"v": 1, "handle": handle, "kind": "question", "id": "t_1", "badge": 0, "ts": now, "title": "hi"})
	if code := post(withText, ed25519.Sign(key, withText)); code != http.StatusBadRequest {
		t.Fatalf("a push with a title must be refused, got %d", code)
	}
	ok, _ := json.Marshal(relaypush.Push{V: 1, Handle: handle, Kind: "question", ID: "t_1", TS: now})
	if code := post(ok, ed25519.Sign(key, []byte("other"))); code != http.StatusUnauthorized {
		t.Fatalf("a bad signature must be refused, got %d", code)
	}
	old, _ := json.Marshal(relaypush.Push{V: 1, Handle: handle, Kind: "question", ID: "t_1", TS: now - 3600})
	if code := post(old, ed25519.Sign(key, old)); code != http.StatusBadRequest {
		t.Fatalf("an old push must be refused, got %d", code)
	}
}

// TestNotificationsThroughTheRelay runs the notification service against the
// relay stand-in: what an agent's question sends for somebody who never chose
// what shows, and for each choice.
func TestNotificationsThroughTheRelay(t *testing.T) {
	for shows, want := range map[string][2]string{
		"":                           {"Claude Code asks a question", "On “vm-03”."},
		notifydomain.ShowsNothing:    {"", ""},
		notifydomain.ShowsWho:        {"Claude Code asks a question", "On “vm-03”."},
		notifydomain.ShowsEverything: {"Claude Code asks on “vm-03”", "q? · launch codes?"},
	} {
		d := askThroughRelay(t, shows)
		if d.Title != want[0] || d.Text != want[1] {
			t.Errorf("showing %q the relay got %q, %q", shows, d.Title, d.Text)
		}
		for _, word := range []string{"launch", "Plan", "q?"} {
			if shows != notifydomain.ShowsEverything && bytes.Contains(d.Body, []byte(word)) {
				t.Errorf("showing %q the relay saw %q: %s", shows, word, d.Body)
			}
		}
	}
}

// askThroughRelay has an agent ask a question and returns the one push the
// relay delivered for it. shows is the owner's choice, "" for none.
func askThroughRelay(t *testing.T, shows string) relaytest.Delivery {
	t.Helper()
	relay, s, srv := world(t)
	e := testkit.New(t)
	svc := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Senders: []notify.Sender{s}, Describe: e.Library, Counter: e.Library,
		Clock: e.Clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	owner, _ := e.Owner(t)
	if shows != "" {
		if _, err := svc.ChangeSettings(ctx, owner, notifydomain.PreferencesChange{Shows: &shows}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Register(ctx, owner, "", notify.DeviceInput{Provider: relaypush.Provider, Token: register(t, srv, s.ServerID(), "phone")}); err != nil {
		t.Fatal(err)
	}
	_, a := e.Session(t, e.Machine(t, "vm-03"), "s1")
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	if _, err := e.Library.Ask(ctx, a, library.AskInput{Title: "Plan", Text: "q?", Notify: "launch codes?", RetryID: "q1"}); err != nil {
		t.Fatal(err)
	}
	for len(sub.C) > 0 {
		if err := svc.Handle(ctx, <-sub.C); err != nil {
			t.Fatal(err)
		}
	}
	d := relay.Delivered()
	if len(d) != 1 || d[0].Kind != notifydomain.KindQuestion || !strings.HasPrefix(d[0].ID, "t_") || d[0].Badge != 1 {
		t.Fatalf("delivered %+v", d)
	}
	return d[0]
}

// A relay that says "too many" is asked once more after a pause, and not a
// third time.
func TestSendAsksOnceMoreAfterTooMany(t *testing.T) {
	for _, tc := range []struct {
		name          string
		refuse, calls int
		wantErr       bool
	}{
		{"it passes the second time", 1, 2, false},
		{"it is refused twice", 5, 2, true},
		{"it passes at once", 0, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if calls++; calls <= tc.refuse {
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				w.WriteHeader(http.StatusAccepted)
			}))
			defer srv.Close()
			var waited []time.Duration
			s, err := relaypush.New(relaypush.Config{URL: srv.URL, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)),
				Wait: func(_ context.Context, d time.Duration) error { waited = append(waited, d); return nil }})
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.Send(ctx, json.RawMessage(`{"handle":"h"}`), notify.Message{Kind: notifydomain.KindQuestion, ThreadID: "t_1"})
			if (err != nil) != tc.wantErr || calls != tc.calls || len(waited) != tc.calls-1 {
				t.Fatalf("error %v after %d calls and %d pauses", err, calls, len(waited))
			}
			for _, d := range waited {
				if d != 2*time.Second {
					t.Fatalf("it paused %s, want 2s", d)
				}
			}
		})
	}
}

// Another failure is not asked again: only "too many" passes by waiting.
func TestSendDoesNotRepeatOtherFailures(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	s, err := relaypush.New(relaypush.Config{URL: srv.URL, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)),
		Wait: func(context.Context, time.Duration) error { t.Fatal("it paused"); return nil }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Send(ctx, json.RawMessage(`{"handle":"h"}`), notify.Message{Kind: notifydomain.KindQuestion, ThreadID: "t_1"}); err == nil || calls != 1 {
		t.Fatalf("error %v after %d calls", err, calls)
	}
}

// The relay takes no push whose time stamp is minutes off, so a server with a
// wrong clock learns the relay's time from its answer.
func TestAServerWithAWrongClockStillSends(t *testing.T) {
	for _, off := range []time.Duration{-24 * time.Hour, -15 * time.Minute, 15 * time.Minute, 24 * time.Hour} {
		relay := relaytest.New(handleKey, time.Now)
		asked := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked++
			relay.ServeHTTP(w, r)
		}))
		s, err := relaypush.New(relaypush.Config{URL: srv.URL, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32)),
			Now: func() time.Time { return time.Now().Add(off) }})
		if err != nil {
			t.Fatal(err)
		}
		tok := register(t, srv, s.ServerID(), "native-1")
		asked = 0
		for range 2 {
			if _, err := s.Send(ctx, tok, notify.Message{Kind: notifydomain.KindTest}); err != nil {
				t.Errorf("a clock %v off: %v", off, err)
			}
		}
		if n := len(relay.Delivered()); n != 2 || asked != 3 {
			t.Errorf("a clock %v off: %d arrived in %d requests, want 2 in 3", off, n, asked)
		}
		srv.Close()
	}
}
