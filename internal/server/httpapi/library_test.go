package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The library over HTTP: the query string reaches the service, pages chain
// by cursor, stars round-trip, and agents can't call any of it.
func TestLibraryOverHTTP(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	sk, _ := h.Session(t, h.Machine(t, "vm-03"), "s1")
	page := media.FileRef{SHA256: sha("page"), Size: 4, Type: media.TypeHTML, Name: "page.html"}
	h.Blobs.Put(page.SHA256, []byte("page"))
	var made []string
	for _, title := range []string{"Fix checkout", "Login page", "Billing export"} {
		var out spec.ShowOutput
		h.mustCall(t, "POST", "/v1/posts", sk, spec.ShowInput{Title: title, NewThread: true, RetryID: title,
			Attachments: []spec.Attachment{{File: &page}}}, &out)
		made = append(made, out.ThreadID)
	}

	var first spec.LibraryPage
	h.mustCall(t, "GET", "/v1/library?limit=2", owner, nil, &first)
	if len(first.Items) != 2 || first.Next == "" || first.Counts == nil || first.Counts.Total != 3 {
		t.Fatalf("first page %+v", first)
	}
	var rest spec.LibraryPage
	h.mustCall(t, "GET", "/v1/library?limit=2&cursor="+first.Next, owner, nil, &rest)
	if len(rest.Items) != 1 || rest.Next != "" || rest.Counts != nil {
		t.Fatalf("second page %+v", rest)
	}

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

	for _, q := range []string{"limit=x", "need=maybe", "who=mine", "also=secret", "cursor=%25%25"} {
		if code, e := h.call(t, "GET", "/v1/library?"+q, owner, nil, nil); code != http.StatusBadRequest || e.Kind != "invalid" {
			t.Errorf("%s: %d %+v", q, code, e)
		}
	}
	if code, _ := h.call(t, "POST", "/v1/artifacts/t_missing/star", owner, nil, nil); code != http.StatusNotFound {
		t.Errorf("starring a missing artifact: %d", code)
	}
	for _, c := range [][2]string{{"GET", "/v1/library"}, {"POST", "/v1/artifacts/" + made[0] + "/star"}} {
		if code, _ := h.call(t, c[0], c[1], sk, nil, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
			t.Errorf("an agent calling %s %s got %d", c[0], c[1], code)
		}
	}
}
