package httpapi_test

import (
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
