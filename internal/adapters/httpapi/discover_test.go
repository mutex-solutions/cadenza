package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestDiscoverPendingListsWaitingPairings(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	var waiting, approved spec.PairStartOutput
	h.mustCall(t, "POST", "/api/v1/pair", "", spec.PairStartInput{Hostname: "vm-03"}, &waiting)
	h.mustCall(t, "POST", "/api/v1/pair", "", spec.PairStartInput{Hostname: "box-02"}, &approved)
	h.mustCall(t, "POST", "/api/v1/pair/approve", owner, spec.PairApproveInput{Code: approved.Code, Name: "box-02"}, nil)

	var list spec.PendingPairingList
	h.mustCall(t, "GET", "/api/v1/discover/pending", owner, nil, &list)
	if len(list.Pending) != 1 {
		t.Fatalf("pending = %+v, want one", list.Pending)
	}
	p := list.Pending[0]
	if p.ID != waiting.PairID || p.Code != waiting.Code || p.Name != "vm-03" || p.Hostname != "vm-03" ||
		p.ExpiresAt != waiting.Expires {
		t.Fatalf("pending entry = %+v, start = %+v", p, waiting)
	}
	if code, _ := h.call(t, "GET", "/api/v1/discover/pending", "", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated discover-pending: %d, want 401", code)
	}
	h.Clock.Advance(accessdomain.PairingTTL)
	h.mustCall(t, "GET", "/api/v1/discover/pending", owner, nil, &list)
	if list.Pending == nil || len(list.Pending) != 0 {
		t.Fatalf("pending after expiry = %+v, want an empty list", list.Pending)
	}
}

func TestDiscoverPendingExcludesPublicOriginPairings(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	var local spec.PairStartOutput
	h.mustCall(t, "POST", "/api/v1/pair", "", spec.PairStartInput{Hostname: "vm-03"}, &local)
	attacker := pairAs(t, h, spec.PairStartInput{Hostname: "dinh-laptop"}, "X-Forwarded-For", "203.0.113.9")
	var list spec.PendingPairingList
	h.mustCall(t, "GET", "/api/v1/discover/pending", owner, nil, &list)
	if len(list.Pending) != 1 || list.Pending[0].ID != local.PairID {
		t.Fatalf("pending = %+v, want only the local pairing (not %s)", list.Pending, attacker.PairID)
	}
}

func TestDiscoverPendingIsEmptyInPublicMode(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	var start spec.PairStartOutput
	h.mustCall(t, "POST", "/api/v1/pair", "", spec.PairStartInput{Hostname: "vm-03"}, &start)
	var list spec.PendingPairingList
	h.mustCall(t, "GET", "/api/v1/discover/pending", owner, nil, &list)
	if list.Pending == nil || len(list.Pending) != 0 {
		t.Fatalf("pending in Public mode = %+v, want an empty list", list.Pending)
	}
}

func TestDiscoverPendingIgnoresRotatingForwardedHeader(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	for i := range 9 {
		pairAs(t, h, spec.PairStartInput{Hostname: fmt.Sprintf("spam-%d", i)}, "X-Forwarded-For", fmt.Sprintf("10.9.0.%d", i+1))
	}
	var list spec.PendingPairingList
	h.mustCall(t, "GET", "/api/v1/discover/pending", owner, nil, &list)
	if len(list.Pending) != 3 {
		t.Fatalf("pending = %d rows from one peer with a rotating header, want 3", len(list.Pending))
	}
}

func TestDiscoverPendingSpoofedVictimKeepsVictimShare(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.TrustedProxies = trusted })
	_, owner := h.Owner(t)
	// Behind the trusted proxy the attacker (10.0.0.66) writes the victim's
	// address first; the proxy appends the real peer.
	for range 3 {
		pairAs(t, h, spec.PairStartInput{Hostname: "build-box"}, "X-Forwarded-For", "10.0.0.50, 10.0.0.66")
	}
	victim := pairAs(t, h, spec.PairStartInput{Hostname: "build-box"}, "X-Forwarded-For", "10.0.0.50")
	var list spec.PendingPairingList
	h.mustCall(t, "GET", "/api/v1/discover/pending", owner, nil, &list)
	if len(list.Pending) != 4 || !slices.ContainsFunc(list.Pending, func(p spec.PendingPairing) bool { return p.ID == victim.PairID }) {
		t.Fatalf("pending = %+v, want the attacker's 3 rows and the victim's", list.Pending)
	}
}

func pairAs(t *testing.T, h *harness, in spec.PairStartInput, header, value string) spec.PairStartOutput {
	t.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest("POST", h.srv.URL+"/api/v1/pair", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(header, value)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/pair with %s=%s: %d", header, value, res.StatusCode)
	}
	var out spec.PairStartOutput
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}
