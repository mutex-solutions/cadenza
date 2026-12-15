package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// libraryHarness is a server with three posted threads; made is newest last.
func libraryHarness(t *testing.T) (h *harness, owner, agent string, made []string) {
	t.Helper()
	h = newHarness(t)
	_, owner = h.Owner(t)
	agent, _ = h.Session(t, h.Machine(t, "vm-03"), "s1")
	page := media.FileRef{SHA256: sha("page"), Size: 4, Type: media.TypeHTML, Name: "page.html"}
	h.Blobs.Put(page.SHA256, []byte("page"))
	for _, title := range []string{"Fix checkout", "Login page", "Billing export"} {
		var out spec.ShowOutput
		h.mustCall(t, "POST", "/v1/posts", agent, spec.ShowInput{Title: title, NewThread: true, RetryID: title,
			Attachments: []spec.Attachment{{File: &page}}}, &out)
		made = append(made, out.ThreadID)
	}
	return h, owner, agent, made
}

// Pages chain by cursor over HTTP, and only the first carries counts.
func TestLibraryPagesOverHTTP(t *testing.T) {
	h, owner, _, _ := libraryHarness(t)
	var first, rest spec.LibraryPage
	h.mustCall(t, "GET", "/v1/library?limit=2", owner, nil, &first)
	if len(first.Items) != 2 || first.Next == "" || first.Counts == nil || first.Counts.Total != 3 {
		t.Fatalf("first page %+v", first)
	}
	h.mustCall(t, "GET", "/v1/library?limit=2&cursor="+first.Next, owner, nil, &rest)
	if len(rest.Items) != 1 || rest.Next != "" || rest.Counts != nil {
		t.Fatalf("second page %+v", rest)
	}
}

// The query string reaches the service, and stars round-trip.
func TestLibraryFiltersAndStarsOverHTTP(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	h.mustCall(t, "POST", "/v1/artifacts/"+made[0]+"/star", owner, nil, nil)
	var starred spec.LibraryPage
	h.mustCall(t, "GET", "/v1/library?star=1&q=checkout&who=agents&archived=true", owner, nil, &starred)
	if len(starred.Items) != 1 || starred.Items[0].ID != made[0] || !starred.Items[0].Starred || starred.Counts.Matching != 1 {
		t.Fatalf("starred search %+v", starred)
	}
	h.mustCall(t, "DELETE", "/v1/artifacts/"+made[0]+"/star", owner, nil, nil)
	h.mustCall(t, "GET", "/v1/library?star=true", owner, nil, &starred)
	if len(starred.Items) != 0 {
		t.Fatalf("still starred %+v", starred.Items)
	}
}

// Bad queries are invalid, missing artifacts not found, and agents can't
// call any of it.
func TestLibraryRefusalsOverHTTP(t *testing.T) {
	h, owner, agent, made := libraryHarness(t)
	for _, q := range []string{"limit=x", "need=maybe", "who=mine", "also=secret", "cursor=%25%25"} {
		if code, e := h.call(t, "GET", "/v1/library?"+q, owner, nil, nil); code != http.StatusBadRequest || e.Kind != "invalid" {
			t.Errorf("%s: %d %+v", q, code, e)
		}
	}
	if code, _ := h.call(t, "POST", "/v1/artifacts/t_missing/star", owner, nil, nil); code != http.StatusNotFound {
		t.Errorf("starring a missing artifact: %d", code)
	}
	for _, c := range [][2]string{{"GET", "/v1/library"}, {"POST", "/v1/artifacts/" + made[0] + "/star"}} {
		if code, _ := h.call(t, c[0], c[1], agent, nil, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
			t.Errorf("an agent calling %s %s got %d", c[0], c[1], code)
		}
	}
}

// Without a valid owner token, the library and the stars answer 401 and
// change nothing.
func TestLibraryAnonymousOverHTTP(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	calls := [][2]string{{"GET", "/v1/library"}, {"GET", "/v1/library?q=checkout&star=1"},
		{"POST", "/v1/artifacts/" + made[0] + "/star"}, {"DELETE", "/v1/artifacts/" + made[0] + "/star"},
		{"POST", "/v1/artifacts/t_missing/star"}}
	for _, token := range []string{"", "not-a-token", owner + "x"} {
		for _, c := range calls {
			if code, e := h.call(t, c[0], c[1], token, nil, nil); code != http.StatusUnauthorized || e.Kind != "unauthorized" {
				t.Errorf("%s %s with token %q: %d %+v", c[0], c[1], token, code, e)
			}
		}
	}
	var page spec.LibraryPage
	h.mustCall(t, "GET", "/v1/library?star=1", owner, nil, &page)
	if len(page.Items) != 0 || page.Counts.Starred != 0 {
		t.Fatalf("an anonymous star stuck: %+v", page)
	}
}

// An agent's access request puts the artifact in Needs you until the owner
// answers it; a grant makes the artifact readable beyond the level.
func TestLibraryNeedsYouAndReadableFromPermissions(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	other, actor := h.Session(t, h.Machine(t, "vm-04"), "s2")
	var req spec.OpenRequestOutput
	h.mustCall(t, "POST", "/v1/artifacts/"+made[0]+"/request", other, spec.OpenRequestInput{Reason: "to compare"}, &req)
	if req.RequestID == "" {
		t.Fatalf("request %+v", req)
	}
	var need spec.LibraryPage
	h.mustCall(t, "GET", "/v1/library?need=1", owner, nil, &need)
	if len(need.Items) != 1 || need.Items[0].ID != made[0] || !need.Items[0].NeedsYou || need.Counts.NeedsYou != 1 {
		t.Fatalf("needs you %+v", need)
	}
	h.mustCall(t, "POST", "/v1/access-requests/"+req.RequestID+"/decide", owner, spec.DecideInput{Decision: spec.DecisionDeny}, nil)
	h.mustCall(t, "GET", "/v1/library?need=1", owner, nil, &need)
	if len(need.Items) != 0 || need.Counts.NeedsYou != 0 {
		t.Fatalf("still needs you %+v", need)
	}
	var readable spec.LibraryPage
	h.mustCall(t, "GET", "/v1/library?also=readable", owner, nil, &readable)
	if len(readable.Items) != 0 {
		t.Fatalf("readable before a grant %+v", readable.Items)
	}
	h.mustCall(t, "POST", "/v1/grants", owner, spec.GrantInput{ArtifactID: made[1], Scope: spec.ScopeSession, SubjectID: actor.SessionID}, nil)
	h.mustCall(t, "GET", "/v1/library?also=readable", owner, nil, &readable)
	if len(readable.Items) != 1 || readable.Items[0].ID != made[1] {
		t.Fatalf("readable %+v", readable.Items)
	}
}
