package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// libraryHarness is a server with three posted threads; made is newest last.
func libraryHarness(t *testing.T) (h *harness, owner, agent string, made []string) {
	t.Helper()
	h = newHarness(t)
	_, owner = h.Owner(t)
	agent, _ = h.Session(t, h.Machine(t, "vm-03"), "s1")
	page := media.FileRef{SHA256: sha("page"), Size: 4, Type: media.TypeHTML, Name: "page.html"}
	h.upload(t, agent, page, []byte("page"))
	for _, title := range []string{"Fix checkout", "Login page", "Billing export"} {
		var out spec.ShowOutput
		h.mustCall(t, "POST", "/api/v1/posts", agent, spec.ShowInput{Title: title, NewThread: true, RetryID: title,
			Attachments: []spec.Attachment{{File: &page}}}, &out)
		made = append(made, out.ThreadID)
	}
	return h, owner, agent, made
}

// Pages chain by cursor over HTTP, and only the first carries counts.
func TestLibraryPagesOverHTTP(t *testing.T) {
	h, owner, _, _ := libraryHarness(t)
	var first, rest spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library?limit=2", owner, nil, &first)
	if len(first.Items) != 2 || first.Next == "" || first.Counts == nil || first.Counts.Total != 3 {
		t.Fatalf("first page %+v", first)
	}
	h.mustCall(t, "GET", "/api/v1/library?limit=2&cursor="+first.Next, owner, nil, &rest)
	if len(rest.Items) != 1 || rest.Next != "" || rest.Counts != nil {
		t.Fatalf("second page %+v", rest)
	}
}

// sessions=1 adds the counts of the sessions on the page; without it the
// answer is as it was.
func TestLibrarySessionCountsOverHTTP(t *testing.T) {
	h, owner, _, _ := libraryHarness(t)
	var with, without spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library?limit=1&sessions=1", owner, nil, &with)
	if len(with.Sessions) != 1 || with.Sessions[0] != (spec.LibrarySessionCount{ID: with.Items[0].SessionID, Total: 3, Unread: 3}) {
		t.Fatalf("session counts %+v", with.Sessions)
	}
	h.mustCall(t, "GET", "/api/v1/library?limit=1", owner, nil, &without)
	if without.Sessions != nil {
		t.Fatalf("counts nobody asked for: %+v", without.Sessions)
	}
}

// The query string reaches the service, and stars round-trip.
func TestLibraryFiltersAndStarsOverHTTP(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	h.mustCall(t, "POST", "/api/v1/artifacts/"+made[0]+"/star", owner, nil, nil)
	var starred spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library?star=1&q=checkout&who=agents&archived=true", owner, nil, &starred)
	if len(starred.Items) != 1 || starred.Items[0].ID != made[0] || !starred.Items[0].Starred || starred.Counts.Matching != 1 {
		t.Fatalf("starred search %+v", starred)
	}
	h.mustCall(t, "DELETE", "/api/v1/artifacts/"+made[0]+"/star", owner, nil, nil)
	h.mustCall(t, "GET", "/api/v1/library?star=true", owner, nil, &starred)
	if len(starred.Items) != 0 {
		t.Fatalf("still starred %+v", starred.Items)
	}
}

// The counts name the agents that have work here, and a server says so with
// none too: by that an app knows it can filter by agent and by Only you.
func TestLibraryByAgentAndOnlyYouOverHTTP(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	var none struct {
		Counts map[string]any `json:"counts"`
	}
	h.mustCall(t, "GET", "/api/v1/library", owner, nil, &none)
	if agents, ok := none.Counts["agents"].([]any); !ok || len(agents) != 0 {
		t.Fatalf("agents of an empty library: %#v, want []", none.Counts["agents"])
	}
	h, owner, _, made := libraryHarness(t)
	var all, mine, others spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library", owner, nil, &all)
	if len(all.Counts.Agents) != 1 || all.Counts.Agents[0] != all.Items[0].Agent {
		t.Fatalf("agents %q, want that of %+v", all.Counts.Agents, all.Items[0])
	}
	h.mustCall(t, "GET", "/api/v1/library?agent="+all.Counts.Agents[0], owner, nil, &mine)
	h.mustCall(t, "GET", "/api/v1/library?agent=nobody", owner, nil, &others)
	if len(mine.Items) != 3 || mine.Counts.Matching != 3 || len(others.Items) != 0 || len(others.Counts.Agents) != 1 {
		t.Fatalf("by agent: %d of its own, %d of nobody's, agents %q", len(mine.Items), len(others.Items), others.Counts.Agents)
	}
	h.mustCall(t, "POST", "/api/v1/artifacts/"+made[1]+"/access", owner, spec.ArtifactAccessInput{Rule: "owner"}, nil)
	h.mustCall(t, "GET", "/api/v1/library?also=only_you", owner, nil, &others)
	if len(others.Items) != 0 {
		t.Fatalf("only you, and the other agents see its title: %+v", others.Items)
	}
	h.mustCall(t, "POST", "/api/v1/artifacts/"+made[1]+"/access", owner, spec.ArtifactAccessInput{Rule: "owner", Hidden: true}, nil)
	h.mustCall(t, "GET", "/api/v1/library?also=only_you", owner, nil, &mine)
	if len(mine.Items) != 1 || mine.Items[0].ID != made[1] || mine.Counts.Matching != 1 {
		t.Fatalf("only you: %+v", mine.Items)
	}
}

// Bad queries are invalid, missing artifacts not found, and agents can't
// call any of it.
func TestLibraryRefusalsOverHTTP(t *testing.T) {
	h, owner, agent, made := libraryHarness(t)
	for _, q := range []string{"limit=x", "need=maybe", "sessions=x", "who=mine", "also=secret", "cursor=%25%25"} {
		if code, e := h.call(t, "GET", "/api/v1/library?"+q, owner, nil, nil); code != http.StatusBadRequest || e.Kind != "invalid" {
			t.Errorf("%s: %d %+v", q, code, e)
		}
	}
	if code, _ := h.call(t, "POST", "/api/v1/artifacts/t_missing/star", owner, nil, nil); code != http.StatusNotFound {
		t.Errorf("starring a missing artifact: %d", code)
	}
	for _, c := range [][2]string{{"GET", "/api/v1/library"}, {"POST", "/api/v1/artifacts/" + made[0] + "/star"}} {
		if code, _ := h.call(t, c[0], c[1], agent, nil, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
			t.Errorf("an agent calling %s %s got %d", c[0], c[1], code)
		}
	}
}

// Without a valid owner token, the library and the stars answer 401 and
// change nothing.
func TestLibraryAnonymousOverHTTP(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	calls := [][2]string{{"GET", "/api/v1/library"}, {"GET", "/api/v1/library?q=checkout&star=1"},
		{"POST", "/api/v1/artifacts/" + made[0] + "/star"}, {"DELETE", "/api/v1/artifacts/" + made[0] + "/star"},
		{"POST", "/api/v1/artifacts/t_missing/star"}}
	for _, token := range []string{"", "not-a-token", owner + "x"} {
		for _, c := range calls {
			if code, e := h.call(t, c[0], c[1], token, nil, nil); code != http.StatusUnauthorized || e.Kind != "unauthorized" {
				t.Errorf("%s %s with token %q: %d %+v", c[0], c[1], token, code, e)
			}
		}
	}
	var page spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library?star=1", owner, nil, &page)
	if len(page.Items) != 0 || page.Counts.Starred != 0 {
		t.Fatalf("an anonymous star stuck: %+v", page)
	}
}

// An agent's access request puts the artifact in Needs you until the owner
// answers it; allowing it makes the artifact readable beyond the level.
func TestLibraryNeedsYouAndReadableFromPermissions(t *testing.T) {
	h, owner, _, made := libraryHarness(t)
	other, _ := h.Session(t, h.Machine(t, "vm-04"), "s2")
	var req spec.OpenRequestOutput
	h.mustCall(t, "POST", "/api/v1/artifacts/"+made[0]+"/request", other, spec.OpenRequestInput{Reason: "to compare"}, &req)
	if req.RequestID == "" {
		t.Fatalf("request %+v", req)
	}
	var need spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library?need=1", owner, nil, &need)
	if len(need.Items) != 1 || need.Items[0].ID != made[0] || !need.Items[0].NeedsYou || need.Counts.NeedsYou != 1 {
		t.Fatalf("needs you %+v", need)
	}
	var readable spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library?also=readable", owner, nil, &readable)
	if len(readable.Items) != 0 {
		t.Fatalf("readable before a grant %+v", readable.Items)
	}
	if code := decide(t, h, owner, req.RequestID, spec.DecisionAllowSession); code >= 300 {
		t.Fatalf("allow: %d", code)
	}
	h.mustCall(t, "GET", "/api/v1/library?need=1", owner, nil, &need)
	if len(need.Items) != 0 || need.Counts.NeedsYou != 0 {
		t.Fatalf("still needs you %+v", need)
	}
	h.mustCall(t, "GET", "/api/v1/library?also=readable", owner, nil, &readable)
	if len(readable.Items) != 1 || readable.Items[0].ID != made[0] {
		t.Fatalf("readable %+v", readable.Items)
	}
}

// A search finds words inside an artifact and says where; the field is
// absent without a search, and another account finds nothing of it.
func TestLibrarySearchInsideContentOverHTTP(t *testing.T) {
	h := newHarness(t)
	h.Public(t)
	_, owner := h.Owner(t)
	agent, _ := h.Session(t, h.Machine(t, "vm-03"), "s1")
	page := media.FileRef{SHA256: sha("page"), Size: 4, Type: media.TypeHTML, Name: "page.html"}
	h.upload(t, agent, page, []byte("page"))
	var posted spec.ShowOutput
	h.mustCall(t, "POST", "/api/v1/posts", agent, spec.ShowInput{Title: "Harbour plan", Summary: "Nạo vét the channel", NewThread: true,
		RetryID: "r1", Attachments: []spec.Attachment{{File: &page}}}, &posted)

	for _, q := range []string{"channel", "nao+vet", "harb+chan"} {
		var got spec.LibraryPage
		h.mustCall(t, "GET", "/api/v1/library?q="+q, owner, nil, &got)
		if len(got.Items) != 1 || got.Items[0].Found == nil || *got.Items[0].Found != (spec.LibraryFound{In: spec.FoundText, Post: posted.PostID}) {
			t.Fatalf("search %q: %+v", q, got.Items)
		}
	}
	var raw map[string]any
	h.mustCall(t, "GET", "/api/v1/library?q=channel", owner, nil, &raw)
	found, _ := raw["items"].([]any)[0].(map[string]any)["found"].(map[string]any)
	if len(found) != 2 || found["in"] != "text" || found["post"] != posted.PostID {
		t.Errorf("on the wire: %v", found)
	}
	for _, q := range []string{"", "?q=harbour"} {
		h.mustCall(t, "GET", "/api/v1/library"+q, owner, nil, &raw)
		if _, has := raw["items"].([]any)[0].(map[string]any)["found"]; has {
			t.Errorf("library%s says where it found something", q)
		}
	}
	_, other := h.Member(t, "mai@example.com", account.RoleMember)
	var theirs spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library?q=channel", other, nil, &theirs)
	if len(theirs.Items) != 0 || theirs.Counts.Matching != 0 {
		t.Errorf("another account finds %+v", theirs)
	}
}
