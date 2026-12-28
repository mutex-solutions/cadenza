package keydomain_test

import (
	"crypto/ed25519"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

var now = time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)

var sealed = keywire.Base64(make([]byte, 2160))

func allowed(t *testing.T) *keydomain.Helper {
	t.Helper()
	pub := ed25519.PublicKey(make([]byte, ed25519.PublicKeySize))
	h, err := keydomain.Pair(nil, "o_1", keywire.Pair{Context: keywire.Context{Machine: "m_1"}, Helper: keywire.HelperID(pub), Public: pub}, "statement", "sig", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Approve(keydomain.Approval{Helper: h.ID, Round: 1, Warn: "no", SignIn: "d_0"}, now); err != nil {
		t.Fatal(err)
	}
	return h
}

// request is one of h, in a state, with 600 s to go.
func request(h *keydomain.Helper, state keydomain.RequestState) *keydomain.Request {
	q := keydomain.NewRequest(h, "s_1", keywire.Request{ID: "kr_1", Asked: now.Unix(), Deadline: now.Unix() + 600}, "body", "sig")
	q.State = state
	if state == keydomain.RequestSent {
		q.Sealed = sealed
	}
	return q
}

func TestSettle(t *testing.T) {
	const w, s, l, p, c = keydomain.RequestWaiting, keydomain.RequestSent, keydomain.RequestLive, keydomain.RequestStopping, keydomain.RequestClosed
	fine := func(*keydomain.Helper) {}
	blocked := func(h *keydomain.Helper) { h.State = keydomain.HelperBlocked }
	replaced := func(h *keydomain.Helper) { h.Key = "another" }
	for _, x := range []struct {
		from    keydomain.RequestState
		change  func(*keydomain.Helper)
		live    bool
		after   time.Duration
		to      keydomain.RequestState
		result  string
		missing bool
		waits   bool
	}{
		{w, fine, true, 599 * time.Second, w, "", false, false},
		{w, fine, true, 600 * time.Second, c, "expired", false, true},
		{w, blocked, true, 0, c, "cancelled", false, false},
		{w, replaced, true, 0, c, "cancelled", false, false},
		{w, fine, false, 0, c, "cancelled", false, true},
		{s, fine, true, 599 * time.Second, s, "", false, false},
		{s, fine, true, 600 * time.Second, c, "expired", false, false},
		{s, blocked, true, 0, c, "cancelled", false, false},
		{s, fine, false, 0, c, "cancelled", false, false},
		{l, fine, true, 599 * time.Second, l, "", false, false},
		{l, fine, true, 600 * time.Second, p, "", false, false},
		{l, blocked, true, 0, p, "", false, false},
		{l, replaced, true, 0, p, "", false, false},
		{l, fine, false, 0, p, "", false, false},
		{l, fine, true, 660 * time.Second, c, "unconfirmed", true, false},
		{p, fine, true, 659 * time.Second, p, "", false, false},
		{p, blocked, false, 660 * time.Second, c, "unconfirmed", true, false},
		{c, blocked, false, time.Hour, c, "", false, false},
	} {
		h := allowed(t)
		q := request(h, x.from)
		x.change(h)
		q.Settle(h, x.live, now.Add(x.after))
		if q.State != x.to || q.Result != x.result || q.LastReportMissing != x.missing || h.Unanswered > 0 != x.waits {
			t.Errorf("%+v: %s %q, missing %t, the computer waits %t", x, q.State, q.Result, q.LastReportMissing, h.Unanswered > 0)
		}
		if (q.Sealed != "") != (q.State == s) {
			t.Errorf("%+v: %d sealed letters", x, len(q.Sealed))
		}
	}
}

func TestAnswerTakesOnlyASealedKey(t *testing.T) {
	for what, bad := range map[string]string{"nothing": "", "a byte less": keywire.Base64(make([]byte, 2159)), "a byte more": keywire.Base64(make([]byte, 2161)),
		"a line break": sealed[:80] + "\n" + sealed[80:], "padding": sealed + "=", "the key itself": "npm_not_a_real_key"} {
		h := allowed(t)
		q := request(h, keydomain.RequestWaiting)
		if err := q.Answer(h, bad, "no", "d_1"); !kernel.Is(err, kernel.KindInvalid) || q.State != keydomain.RequestWaiting || q.Sealed != "" {
			t.Errorf("%s: %v, %s", what, err, q.State)
		}
	}
}

// Only the sign-ins that allowed a computer last are told of its requests.
func TestApprovalsHaveALimit(t *testing.T) {
	h := allowed(t)
	for i := range 40 {
		for range 2 {
			if err := h.Approve(keydomain.Approval{Helper: h.ID, Round: 1, Warn: "no", SignIn: fmt.Sprintf("d_%d", i)}, now); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := len(h.ApprovedBy); n != 32 || h.ApprovedBy[31] != "d_39" || h.ApprovedBy[0] != "d_8" {
		t.Errorf("%d sign-ins: %v", n, h.ApprovedBy)
	}
}

func TestStopAndRefuse(t *testing.T) {
	for state, want := range map[keydomain.RequestState][2]string{keydomain.RequestWaiting: {"closed", "closed"}, keydomain.RequestSent: {"closed", kernel.ReasonJustAnswered},
		keydomain.RequestLive: {"stopping", kernel.ReasonJustAnswered}, keydomain.RequestStopping: {"stopping", kernel.ReasonJustAnswered}} {
		h := allowed(t)
		stopped, refused := request(h, state), request(h, state)
		if err := stopped.Stop(h, now); err != nil || string(stopped.State) != want[0] || stopped.Sealed != "" {
			t.Errorf("stop while %s: %s, %v", state, stopped.State, err)
		}
		err := refused.Refuse(h, now)
		if err == nil && (string(refused.State) != want[1] || refused.Result != keydomain.ResultRefused || refused.Sealed != "") {
			t.Errorf("refuse while %s: %s %q", state, refused.State, refused.Result)
		} else if err != nil && (!kernel.HasReason(err, want[1]) || refused.State != state) {
			t.Errorf("refuse while %s: %s, %v", state, refused.State, err)
		}
	}
}

// A check that arrives after the end changes nothing, and gets no key.
func TestCheckAfterTheEnd(t *testing.T) {
	q := &keydomain.Request{State: keydomain.RequestClosed, Result: keywire.EndExit, Uses: 2, Status: 200, Sealed: "left over"}
	want := *q
	if sealed := q.Check(keywire.Statement{Uses: 3, Status: 500}); sealed != "" || *q != want {
		t.Errorf("a check of a closed request: %d letters, now %+v", len(sealed), q)
	}
}
