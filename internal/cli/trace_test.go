package cli

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Agents get people by handle only, so the rest of a person is left out.
func TestTraceLeavesOutEmptyFields(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/artifacts/"+openID+"/trace", spec.Trace{Next: 7, Lines: []spec.TraceLine{
		{Seq: 9, At: 5, ByKind: "agent", Person: &spec.Person{Handle: "ana"}, Action: "shared", About: &spec.Person{Handle: "mai"}, RoleTo: "edit"},
		{Seq: 8, At: 4, ByKind: "server", Action: "opened", Version: 2}}})
	r := f.run("", "trace", openID)
	want := `{"lines":[{"seq":9,"at":5,"by_kind":"agent","action":"shared","role_to":"edit","person":{"handle":"ana"},"about":{"handle":"mai"}},` +
		`{"seq":8,"at":4,"by_kind":"server","action":"opened","version":2}],"next":7}`
	if got := strings.TrimSpace(r.out.String()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
