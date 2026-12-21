package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// decideTimeout bounds an answer to an access request: it is one short
// transaction, so anything near this is a hang.
const decideTimeout = 10 * time.Second

// decide answers an access request as the owner and returns the status, or
// fails the test if no answer comes within decideTimeout.
func decide(t *testing.T, h *harness, owner, requestID, decision string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), decideTimeout)
	defer cancel()
	body, _ := json.Marshal(spec.DecideInput{Decision: decision})
	req, _ := http.NewRequestWithContext(ctx, "POST", h.srv.URL+"/api/v1/access-requests/"+requestID+"/decide", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+owner)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s took longer than %s: %v", decision, decideTimeout, err)
	}
	res.Body.Close()
	return res.StatusCode
}

// Allowing an access request, for the machine or for the session, answers
// at once on the in-memory store every HTTP test uses (one connection), and
// the agent then reads the artifact. Checking that the session or machine
// still exists must read inside the transaction, or it waits for a
// connection forever.
func TestAllowingARequestOverHTTP(t *testing.T) {
	for _, decision := range []string{spec.DecisionAllow, spec.DecisionAllowSession} {
		t.Run(decision, func(t *testing.T) {
			h, owner, _, made := libraryHarness(t)
			reader, _ := h.Session(t, h.Machine(t, "vm-04"), "s2")
			if code, _ := h.call(t, "GET", "/api/v1/artifacts/"+made[0], reader, nil, nil); code != http.StatusForbidden {
				t.Fatalf("another machine's work at level 2 must need a request: %d", code)
			}
			var req spec.OpenRequestOutput
			h.mustCall(t, "POST", "/api/v1/artifacts/"+made[0]+"/request", reader, spec.OpenRequestInput{Reason: "to compare"}, &req)
			if code := decide(t, h, owner, req.RequestID, decision); code >= 300 {
				t.Fatalf("%s: %d", decision, code)
			}
			h.mustCall(t, "GET", "/api/v1/artifacts/"+made[0], reader, nil, nil)
			var grants spec.GrantList
			h.mustCall(t, "GET", "/api/v1/grants", owner, nil, &grants)
			if len(grants.Grants) != 1 || grants.Grants[0].ArtifactID != made[0] {
				t.Fatalf("grants %+v", grants.Grants)
			}
		})
	}
}

// Removing a machine closes its open requests: allowing one from a machine
// removed since it asked answers at once with 409 and grants nothing.
func TestAllowingARemovedMachineOverHTTP(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	reader, actor := h.Session(t, h.Machine(t, "vm-04"), "s2")
	var req spec.OpenRequestOutput
	h.mustCall(t, "POST", "/api/v1/artifacts/"+made[0]+"/request", reader, spec.OpenRequestInput{}, &req)
	h.mustCall(t, "DELETE", "/api/v1/machines/"+actor.MachineID, owner, nil, nil)
	var open spec.AccessRequestList
	h.mustCall(t, "GET", "/api/v1/access-requests", owner, nil, &open)
	if len(open.Requests) != 0 {
		t.Fatalf("a removed machine's requests close: %+v", open.Requests)
	}
	if code := decide(t, h, owner, req.RequestID, spec.DecisionAllow); code != http.StatusConflict {
		t.Fatalf("allowing a removed machine: %d", code)
	}
	var grants spec.GrantList
	h.mustCall(t, "GET", "/api/v1/grants", owner, nil, &grants)
	if len(grants.Grants) != 0 {
		t.Fatalf("grants %+v", grants.Grants)
	}
}

// Undo after allowing takes the permission back and the request waits in the
// owner's list again, so its card comes back.
func TestUndoAllowOverHTTP(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	reader, _ := h.Session(t, h.Machine(t, "vm-04"), "s2")
	var req spec.OpenRequestOutput
	h.mustCall(t, "POST", "/api/v1/artifacts/"+made[0]+"/request", reader, spec.OpenRequestInput{Reason: "to compare"}, &req)
	if code := decide(t, h, owner, req.RequestID, spec.DecisionAllowSession); code >= 300 {
		t.Fatalf("allow: %d", code)
	}
	h.mustCall(t, "POST", "/api/v1/access-requests/"+req.RequestID+"/undo", owner, nil, nil)
	var open spec.AccessRequestList
	h.mustCall(t, "GET", "/api/v1/access-requests", owner, nil, &open)
	if len(open.Requests) != 1 || open.Requests[0].ID != req.RequestID {
		t.Fatalf("the request is back: %+v", open.Requests)
	}
	var grants spec.GrantList
	h.mustCall(t, "GET", "/api/v1/grants", owner, nil, &grants)
	if len(grants.Grants) != 0 {
		t.Fatalf("grants %+v", grants.Grants)
	}
	if code, _ := h.call(t, "GET", "/api/v1/artifacts/"+made[0], reader, nil, nil); code != http.StatusForbidden {
		t.Fatalf("the agent still reads it: %d", code)
	}
}
