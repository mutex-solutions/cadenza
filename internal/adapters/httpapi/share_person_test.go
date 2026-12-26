package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Another role, a removal with a new address and an invitation taken back,
// over the API.
func TestChangingAPersonOverTheAPI(t *testing.T) {
	h := newHarness(t)
	h.Public(t)
	_, chi := h.Person(t, "chi")
	baoID, bao := h.Person(t, "bao")
	note, _ := h.sharedNote(t, chi, "Trip")
	artifact := "/api/v1/artifacts/" + note
	person := artifact + "/people/" + string(baoID)

	var link spec.ShareLink
	h.mustCall(t, "POST", artifact+"/links", chi, spec.ShareLinkInput{Role: spec.RoleView, SendID: "press-0001"}, &link)
	h.mustCall(t, "POST", "/api/v1/share-links/accept", bao, spec.ShareLinkTokenInput{Token: link.Address}, nil)
	var out spec.SharePersonChanged
	h.mustCall(t, "POST", person, chi, spec.SharePersonInput{Role: spec.RoleEdit}, &out)
	if out.With == nil || out.With.Role != spec.RoleEdit || out.With.Person == nil || out.With.Person.Handle != "bao" || out.Link != nil {
		t.Errorf("another role: %+v", out)
	}
	for what, c := range map[string]struct {
		token string
		in    spec.SharePersonInput
		want  int
	}{
		"by somebody who may edit": {bao, spec.SharePersonInput{Removed: true}, http.StatusNotFound},
		"nothing":                  {chi, spec.SharePersonInput{}, http.StatusBadRequest},
	} {
		if status, _ := h.call(t, "POST", person, c.token, c.in, nil); status != c.want {
			t.Errorf("%s: %d, want %d", what, status, c.want)
		}
	}
	out = spec.SharePersonChanged{}
	h.mustCall(t, "POST", person, chi, spec.SharePersonInput{Removed: true, RenewLink: true}, &out)
	if out.With != nil || out.Link == nil || out.Link.ID != link.ID || out.Link.Address == "" || out.Link.Address == link.Address {
		t.Errorf("removed: %+v", out)
	}
	if status, _ := h.call(t, "GET", artifact+"/note", bao, nil, nil); status != http.StatusNotFound {
		t.Errorf("Bao, removed, reads it: %d", status)
	}
	h.takesBack(t, artifact, chi)
}

// takesBack invites an address to Chi's artifact, takes that back, and wants
// nobody on it.
func (h *harness) takesBack(t *testing.T, artifact, chi string) {
	t.Helper()
	var given spec.ShareGiven
	h.mustCall(t, "POST", artifact+"/people", chi, spec.ShareGiveInput{To: "new@acme.dev", Role: spec.RoleView}, &given)
	h.mustCall(t, "POST", artifact+"/people/"+given.With.LinkID, chi, spec.SharePersonInput{Removed: true}, nil)
	var sharing spec.ArtifactSharing
	h.mustCall(t, "GET", artifact+"/sharing", chi, nil, &sharing)
	if len(sharing.People) != 0 || sharing.TakenDown {
		t.Errorf("after both: %+v", sharing)
	}
}

// A report of somebody else's artifact reaches the admin, who closes it to
// everybody but its owner.
func TestReportingAnArtifactOverTheAPI(t *testing.T) {
	h := newHarness(t)
	_, admin := h.Public(t)
	chiID, chi := h.Person(t, "chi")
	baoID, bao := h.Person(t, "bao")
	note, _ := h.sharedNote(t, chi, "Trip")
	h.place(t, chiID, note, baoID, librarydomain.RoleView, librarydomain.ShareIn)
	h.mustCall(t, "POST", "/api/v1/shared-artifacts/"+note+"/report", bao, spec.ShareReportInput{Reason: "rude", Version: 1}, nil)
	var list spec.AccountReportList
	h.mustCall(t, "GET", "/api/v1/admin/reports", admin, nil, &list)
	if len(list.Reports) != 1 {
		t.Fatalf("the admin has %+v", list)
	}
	h.mustCall(t, "GET", "/api/v1/admin/reports/"+list.Reports[0].ID, admin, nil, nil)
	h.mustCall(t, "POST", "/api/v1/admin/reports/"+list.Reports[0].ID+"/resolve", admin, spec.ReportResolveInput{Action: spec.ReportRemoved}, nil)
	for token, want := range map[string]int{bao: http.StatusNotFound, chi: http.StatusOK} {
		if status, _ := h.call(t, "GET", "/api/v1/artifacts/"+note+"/note", token, nil, nil); status != want {
			t.Errorf("after the takedown: %d, want %d", status, want)
		}
	}
	var sharing spec.ArtifactSharing
	h.mustCall(t, "GET", "/api/v1/artifacts/"+note+"/sharing", chi, nil, &sharing)
	if !sharing.TakenDown {
		t.Error("its owner isn't told")
	}
}
