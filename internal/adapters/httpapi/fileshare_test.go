package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Export an agent's artifact as a .cadenza file and open it again: your
// own file opens at once, read-only, marked with where it came from.
func TestCadenzaFileOverHTTP(t *testing.T) {
	h, owner, agent, made := libraryHarness(t)
	var out spec.ExportFileOutput
	if code, e := h.call(t, "POST", "/api/v1/artifacts/"+made[0]+"/export", owner, spec.ExportFileInput{SenderName: "Alex Le"}, &out); code != http.StatusCreated {
		t.Fatalf("export: %d %+v", code, e)
	}
	if out.File.Name != "fix-checkout.cadenza" || out.URL == "" {
		t.Fatalf("export: %+v", out)
	}
	if code, _ := h.call(t, "POST", "/api/v1/artifacts/"+made[0]+"/export", agent, spec.ExportFileInput{}, nil); code != http.StatusForbidden {
		t.Fatalf("agents cannot export: %d", code)
	}
	var opened spec.OpenFileOutput
	h.mustCall(t, "POST", "/api/v1/artifact-files/open", owner, spec.OpenFileInput{File: out.File}, &opened)
	if opened.Status != spec.OpenFileOpened || opened.ArtifactID == "" {
		t.Fatalf("open: %+v", opened)
	}
	var v spec.ThreadView
	h.mustCall(t, "GET", "/api/v1/threads/"+opened.ArtifactID, owner, nil, &v)
	if v.Origin == nil || v.Origin.Sender != "Alex Le" || v.Thread.Title != "Fix checkout" {
		t.Fatalf("opened artifact: %+v %+v", v.Thread, v.Origin)
	}
	var other spec.ThreadView
	h.mustCall(t, "GET", "/api/v1/threads/"+made[1], owner, nil, &other)
	if other.Origin != nil {
		t.Fatalf("an agent's artifact has no file origin: %+v", other.Origin)
	}
}
