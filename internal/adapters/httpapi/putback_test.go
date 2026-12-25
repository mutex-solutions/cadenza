package httpapi_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Putting a version back over HTTP: an app learns from the version that the
// server can, only the owner may, and a newer version stops it.
func TestPutBackOverHTTP(t *testing.T) {
	h, owner, agent, _ := libraryHarness(t)
	var v spec.Version
	h.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	if !slices.Contains(v.Features, spec.FeaturePutBack) {
		t.Fatalf("the version doesn't name it: %v", v.Features)
	}
	var out spec.PublishOutput
	for _, body := range []string{"one", "two"} {
		var d spec.DraftOutput
		h.mustCall(t, "POST", "/api/v1/drafts", owner, spec.DraftInput{Title: "Plan", Body: body, ArtifactID: out.ArtifactID}, &d)
		h.mustCall(t, "POST", "/api/v1/drafts/"+d.ID+"/publish", owner, nil, &out)
	}
	path := "/api/v1/artifacts/" + out.ArtifactID + "/put-back"
	if code, _ := h.call(t, "POST", path, agent, spec.PutBackInput{Version: 1, BaseVersion: 2}, nil); code != http.StatusForbidden {
		t.Fatalf("an agent put a version back: %d", code)
	}
	if code, e := h.call(t, "POST", path, owner, spec.PutBackInput{Version: 1, BaseVersion: 1}, nil); code != http.StatusConflict || e.ArtifactID != out.ArtifactID {
		t.Fatalf("over a version not seen: %d %+v", code, e)
	}
	if code, e := h.call(t, "POST", path, owner, spec.PutBackInput{Version: 1, BaseVersion: 2}, &out); code != http.StatusCreated || out.Version != 3 {
		t.Fatalf("put back: %d %+v %+v", code, e, out)
	}
	var view spec.ThreadView
	h.mustCall(t, "GET", "/api/v1/threads/"+out.ArtifactID, owner, nil, &view)
	if p := view.Posts[2]; p.Summary != "one" || p.RestoredFrom != 1 {
		t.Fatalf("version 3 is %+v", p)
	}
}
