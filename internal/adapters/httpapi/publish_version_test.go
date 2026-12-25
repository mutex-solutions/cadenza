package httpapi_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The request list names the version an allow would send and whether the
// copy keeps up to date. An allow that names an older version is a 409 that
// says what to do; the list then names the newer one, and allowing that
// sends it.
func TestAllowNamesTheVersionTheOwnerSaw(t *testing.T) {
	w := newWorld(t)
	var asked spec.AgentShareOutput
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/share", w.agent, spec.AgentShareInput{ToPerson: "@bao", Host: "Mutex", Sync: true}, &asked)
	shown := func() spec.PublishRequest {
		t.Helper()
		var reqs spec.PublishRequestList
		w.home.mustCall(t, "GET", "/api/v1/publish-requests", w.owner, nil, &reqs)
		if len(reqs.Requests) != 1 || reqs.Requests[0].ID != asked.RequestID {
			t.Fatalf("requests: %+v", reqs.Requests)
		}
		return reqs.Requests[0]
	}
	first := shown()
	if first.Version == 0 || !first.Sync {
		t.Fatalf("the request names version %d, sync %v", first.Version, first.Sync)
	}
	w.post(t, "Promo", w.thread)
	const decide = "/api/v1/publish-requests/"
	code, e := w.home.call(t, "POST", decide+asked.RequestID+"/decide", w.owner,
		spec.PublishDecisionInput{Decision: spec.PublishAllow, Version: first.Version}, nil)
	if code != http.StatusConflict || e.Kind != "conflict" || e.Fix == "" {
		t.Fatalf("allowing the older version: %d %+v", code, e)
	}
	if len(w.shared(t, w.bao)) != 0 {
		t.Fatal("a refused allow sent a copy")
	}
	second := shown()
	if second.Version != first.Version+1 {
		t.Fatalf("after the refusal the request names version %d, want %d", second.Version, first.Version+1)
	}
	w.home.mustCall(t, "POST", decide+asked.RequestID+"/decide", w.owner,
		spec.PublishDecisionInput{Decision: spec.PublishAllow, Version: second.Version}, nil)
	var sent spec.SentCopyList
	w.home.mustCall(t, "GET", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, nil, &sent)
	if len(sent.Copies) != 1 || sent.Copies[0].Version != second.Version || len(w.shared(t, w.bao)) != 1 {
		t.Fatalf("the allowed copy: %+v", sent.Copies)
	}
}

// An app learns from the version that the server checks what an allow names.
func TestTheServerNamesAllowByVersion(t *testing.T) {
	w := newWorld(t)
	var v spec.Version
	w.home.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	if !slices.Contains(v.Features, spec.FeatureAllowVersion) {
		t.Fatalf("the version doesn't name allow-version: %v", v.Features)
	}
}
