package httpapi_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The apps offer the new Share only where the server names it, and the server
// then does what they ask: a page with a name and an end, and telling somebody.
func TestTheServerNamesTheNewShare(t *testing.T) {
	w := newWorld(t)
	var v spec.Version
	w.home.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	for _, word := range []string{spec.FeatureSeveralLinks, spec.FeatureGive} {
		if !slices.Contains(v.Features, word) {
			t.Errorf("the version doesn't name %q: %v", word, v.Features)
		}
	}
	var page spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID, Name: "Customer"}, &page)
	if page.Name != "Customer" {
		t.Errorf("published %+v", page)
	}
	code, out := w.home.raw(t, "POST", "/api/v1/copies/"+page.ID+"/tell", w.owner, spec.PageTellInput{To: "@bao"})
	wantStatus(t, "tell", code, out, http.StatusOK)
}
