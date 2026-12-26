package e2e

import "testing"

func TestAppsDiscoverInvitationsToOriginals(t *testing.T) {
	w := openTown(t, "")
	id := w.long.posts("Plan", "Dates").thread
	w.long.ok("POST", "/api/v1/artifacts/"+id+"/people", obj{"to": "@mai", "role": "view"})
	inbox := func(query string) []obj {
		return list(w.mai.ok("GET", "/api/v1/shared?"+query, nil), "items")
	}
	if got := inbox("pages=true"); len(got) != 0 {
		t.Fatalf("old app got an invitation it cannot open: %v", got)
	}
	// Like receivedItems in both apps, ask for originals only if advertised.
	query := "pages=true"
	if !w.base.has("share") {
		t.Skip("the server does not advertise Share yet")
	}
	query += "&what=copy,page,original"
	if got := inbox(query); len(got) != 1 || str(got[0], "id") != id {
		t.Fatalf("app asked for %s and got %d invitations; explicit opt-in got %d", query, len(got), len(inbox("what=copy,page,original")))
	}
}
