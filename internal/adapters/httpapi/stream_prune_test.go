// A resume must distinguish an empty retained history from no changes.
package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

func TestResumeAfterEveryChangeWasPruned(t *testing.T) {
	a, p, _, first := streamAPI(t)
	ctx := t.Context()
	rows, err := a.d.Events.ListEvents(ctx, p.Owner, first, 10)
	if err != nil || len(rows) == 0 {
		t.Fatalf("want a missed change: %v, %v", rows, err)
	}
	if _, err := a.d.Events.DeleteEventsBefore(ctx, rows[len(rows)-1].At.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	// Start a new bus from storage, just as after a restart.
	last, err := a.d.Events.MaxSeq(ctx)
	if err != nil {
		t.Fatal(err)
	}
	a.d.Bus = eventlog.NewBus(last)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/events?after="+strconv.FormatInt(first, 10), nil)
	if err := a.events(w, r, p); err != nil {
		t.Fatal(err)
	}
	var list spec.EventList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if !list.Reset || list.Last != rows[len(rows)-1].Seq {
		t.Errorf("poll missed %d changes but did not reset: %s", len(rows), w.Body)
	}
	w = httptest.NewRecorder()
	_, follow := a.catchUp(ctx, sse{w: w, rc: http.NewResponseController(w)}, p, first, a.d.Bus.Released())
	if follow || !strings.Contains(w.Body.String(), "event: reset") {
		t.Errorf("stream missed %d changes but did not reset: follow=%v body=%q", len(rows), follow, w.Body)
	}
	w = httptest.NewRecorder()
	_, follow = a.catchUp(ctx, sse{w: w, rc: http.NewResponseController(w)}, p, rows[len(rows)-1].Seq, last)
	if !follow || w.Body.Len() != 0 {
		t.Errorf("caught-up stream must not reset: follow=%v body=%q", follow, w.Body)
	}
}
