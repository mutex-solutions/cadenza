package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestDiscoverPendingListsWaitingPairings(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	var waiting, approved spec.PairStartOutput
	h.mustCall(t, "POST", "/v1/pair", "", spec.PairStartInput{Hostname: "vm-03"}, &waiting)
	h.mustCall(t, "POST", "/v1/pair", "", spec.PairStartInput{Hostname: "box-02"}, &approved)
	h.mustCall(t, "POST", "/v1/pair/approve", owner, spec.PairApproveInput{Code: approved.Code, Name: "box-02"}, nil)

	var list spec.PendingPairingList
	h.mustCall(t, "GET", "/v1/discover/pending", owner, nil, &list)
	if len(list.Pending) != 1 {
		t.Fatalf("pending = %+v, want one", list.Pending)
	}
	p := list.Pending[0]
	if p.ID != waiting.PairID || p.Code != waiting.Code || p.Name != "vm-03" || p.Hostname != "vm-03" ||
		p.ExpiresAt != waiting.Expires {
		t.Fatalf("pending entry = %+v, start = %+v", p, waiting)
	}
	if code, _ := h.call(t, "GET", "/v1/discover/pending", "", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated discover-pending: %d, want 401", code)
	}
	h.Clock.Advance(accessdomain.PairingTTL)
	h.mustCall(t, "GET", "/v1/discover/pending", owner, nil, &list)
	if list.Pending == nil || len(list.Pending) != 0 {
		t.Fatalf("pending after expiry = %+v, want an empty list", list.Pending)
	}
}

func TestDiscoverPendingExcludesPublicOriginPairings(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	var local spec.PairStartOutput
	h.mustCall(t, "POST", "/v1/pair", "", spec.PairStartInput{Hostname: "vm-03"}, &local)
	attacker := pairAs(t, h, spec.PairStartInput{Hostname: "dinh-laptop"}, "X-Forwarded-For", "203.0.113.9")
	var list spec.PendingPairingList
	h.mustCall(t, "GET", "/v1/discover/pending", owner, nil, &list)
	if len(list.Pending) != 1 || list.Pending[0].ID != local.PairID {
		t.Fatalf("pending = %+v, want only the local pairing (not %s)", list.Pending, attacker.PairID)
	}
}

func TestDiscoverPendingIsEmptyInPublicMode(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	var start spec.PairStartOutput
	h.mustCall(t, "POST", "/v1/pair", "", spec.PairStartInput{Hostname: "vm-03"}, &start)
	var list spec.PendingPairingList
	h.mustCall(t, "GET", "/v1/discover/pending", owner, nil, &list)
	if list.Pending == nil || len(list.Pending) != 0 {
		t.Fatalf("pending in Public mode = %+v, want an empty list", list.Pending)
	}
}

func pairAs(t *testing.T, h *harness, in spec.PairStartInput, header, value string) spec.PairStartOutput {
	t.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest("POST", h.srv.URL+"/v1/pair", bytes.NewReader(body))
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
		t.Fatalf("POST /v1/pair with %s=%s: %d", header, value, res.StatusCode)
	}
	var out spec.PairStartOutput
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}
