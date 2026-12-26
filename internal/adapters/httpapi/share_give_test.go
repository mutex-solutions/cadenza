package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An artifact given, accepted and left again, over the API.
func TestGivingAnArtifactOverTheAPI(t *testing.T) {
	h := newHarness(t)
	h.Public(t)
	_, chi := h.Person(t, "chi")
	_, bao := h.Person(t, "bao")
	note, _ := h.sharedNote(t, chi, "Trip")
	people := "/api/v1/artifacts/" + note + "/people"

	var given, mailed spec.ShareGiven
	h.mustCall(t, "POST", people, chi, spec.ShareGiveInput{To: "@bao", Role: spec.RoleEdit}, &given)
	if given.With.Person == nil || given.With.Person.Handle != "bao" || given.With.State != "invited" || given.With.Role != spec.RoleEdit {
		t.Errorf("given: %+v", given)
	}
	h.mustCall(t, "POST", people, chi, spec.ShareGiveInput{To: "new@acme.dev", Role: spec.RoleView}, &mailed)
	if mailed.With.Person != nil || mailed.With.To != "new@acme.dev" || mailed.With.LinkID == "" {
		t.Errorf("given to an address: %+v", mailed)
	}
	refuses := func(what, token string, in spec.ShareGiveInput, want int) {
		t.Helper()
		if status, _ := h.call(t, "POST", people, token, in, nil); status != want {
			t.Errorf("%s: %d, want %d", what, status, want)
		}
	}
	refuses("by who is only invited", bao, spec.ShareGiveInput{To: "@chi", Role: spec.RoleView}, http.StatusNotFound)
	refuses("another role", chi, spec.ShareGiveInput{To: "@bao", Role: spec.RoleView}, http.StatusConflict)
	refuses("a role nobody knows", chi, spec.ShareGiveInput{To: "@bao", Role: "owner"}, http.StatusBadRequest)

	h.acceptsAndLeaves(t, note, chi, bao)
}

// acceptsAndLeaves is the rest: Bao takes Chi's invitation to note, then leaves.
func (h *harness) acceptsAndLeaves(t *testing.T, note, chi, bao string) {
	t.Helper()
	sharing := func(token string) spec.ArtifactSharing {
		t.Helper()
		var out spec.ArtifactSharing
		h.mustCall(t, "GET", "/api/v1/artifacts/"+note+"/sharing", token, nil, &out)
		return out
	}
	var item spec.SharedItem
	h.mustCall(t, "POST", "/api/v1/shared/"+note+"/decide", bao, spec.ShareDecisionInput{Decision: "once"}, &item)
	if item.ID != note || item.Title != "Trip" || item.What != "original" {
		t.Errorf("accepted: %+v", item)
	}
	in := spec.ShareGiveInput{To: "@chi", Role: spec.RoleView}
	if status, _ := h.call(t, "POST", "/api/v1/artifacts/"+note+"/people", bao, in, nil); status != http.StatusNotFound {
		t.Errorf("given by who may edit: %d", status)
	}
	if got := sharing(chi).People; len(got) != 2 {
		t.Errorf("the owner sees %+v", got)
	}
	if got := sharing(bao).People; len(got) != 1 || got[0].To != "" || got[0].LinkID != "" {
		t.Errorf("Bao sees who is only invited: %+v", got)
	}
	h.mustCall(t, "DELETE", "/api/v1/shared-artifacts/"+note, bao, nil, nil)
	if status, _ := h.call(t, "GET", "/api/v1/artifacts/"+note+"/sharing", bao, nil, nil); status != http.StatusNotFound {
		t.Errorf("after leaving: %d", status)
	}
}
