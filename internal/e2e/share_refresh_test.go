package e2e

import (
	"net/http"
	"testing"
)

func TestOlderAppStopsRefreshingWhenItNeedsAnUpdate(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		id := w.long.note("Offer")
		w.long.lets(w.mai, id, "edit")
		w.long.shows = ""
		path := "/api/v1/threads/" + id
		w.long.ok("GET", path, nil)
		w.mai.ok("POST", "/api/v1/artifacts/"+id+"/note", obj{"base_version": 1, "body": "# Offer\n\nTen days."})
		code, out := w.long.do(w.long.owner, "GET", path, nil)
		e, _ := out["error"].(obj)
		if str(e, "reason") != "needs_update" {
			t.Fatalf("expected an update notice, got %d %v", code, e)
		}
		// The 0.3.9 thread refresh queue retries conflicts. A forbidden read
		// stops the queue without signing the person out or reporting a deletion.
		if code != http.StatusForbidden || str(e, "kind") != "forbidden" {
			t.Errorf("old app will retry a permanent refusal: %d %s", code, str(e, "kind"))
		}
	})
}
