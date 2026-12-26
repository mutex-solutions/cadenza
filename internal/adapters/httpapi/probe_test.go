package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Trying another id should not rebuild every other field of the request.
func TestProbePreparesBodiesBeforeTryingIDs(t *testing.T) {
	h := newHarness(t)
	e := spec.Endpoint{Name: "count-bodies", Method: http.MethodPost, Path: "/api/v1/count-bodies", Input: spec.NoteSaveInput{}}
	built := 0
	bodies[e.Name] = func(map[string]string) any {
		built++
		return spec.NoteSaveInput{BaseVersion: 1, Body: "hello"}
	}
	t.Cleanup(func() { delete(bodies, e.Name) })
	places := slotsOf(e, nil)
	if len(places) < 2 || built == 0 {
		t.Fatal("need a prepared body with multiple fields")
	}
	prepared := built
	for _, p := range places {
		for _, word := range []string{"first", "second"} {
			p.ask(h, t, "", word)
		}
	}
	if built != prepared {
		t.Errorf("trying two ids rebuilt request bodies %d times, want 0", built-prepared)
	}
}

func TestProbeHeadersStayWithTheirServer(t *testing.T) {
	h := newHarness(t)
	old := http.DefaultClient.Transport
	tap := tapped(t, h)
	if http.DefaultClient.Transport != old {
		t.Error("recording one server changed the shared HTTP client")
	}
	e := spec.Endpoint{Name: "read", Method: http.MethodGet, Path: "/api/v1/threads/{id}"}
	places := slotsOf(e, nil)
	places[0].ask(h, t, "", "t_test")
	if tap.headers() == "" {
		t.Error("no response headers recorded for a field probe")
	}
}
