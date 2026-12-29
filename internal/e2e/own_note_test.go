package e2e

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An agent changes its human's own note: it asks to edit, saves the text, is
// refused when the human wrote meanwhile, brings both together and comments.
func TestAnAgentWorksOnItsHumansOwnNote(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		long, mai := w.long, w.mai
		id := long.note("Offer")
		at := "/api/v1/artifacts/" + id
		words := func() (string, json.Number) {
			n := long.ok("GET", at+"/note", nil)
			return str(n, "body"), json.Number(jsonText(n["version"]))
		}
		refused := func(what string, code int, reason string, args ...string) {
			t.Helper()
			out, exit := long.cadenza(args...)
			if said := out + long.stderr.String(); exit != code || !strings.Contains(said, reason) {
				t.Errorf("%s: exit %d: %s", what, exit, said)
			}
		}
		refused("a save before it may edit", spec.ExitNotFound, "not found", "note-save", id, "1", "mine")
		refused("a comment before it may edit", spec.ExitNotFound, "not found", "comment", id, "Hi")
		refused("asking to edit", spec.ExitWaiting, "", "open", id, "--edit", "--reason", "Add the days")
		long.ok("POST", "/api/v1/access-requests/"+long.openRequest(id)+"/decide", obj{"decision": spec.DecisionAllowEdit})
		if got := jsonText(long.mustCadenza("open", id)); !strings.Contains(got, `"can_edit":true`) {
			t.Fatalf("open: %s", got)
		}
		long.mustCadenza("note-save", id, "1", "# Offer\n\nNine days.")

		long.ok("POST", at+"/note", obj{"base_version": 2, "body": "# Offer\n\nNine days, by train."})
		refused("a save over the human's text", spec.ExitError, "nothing was saved", "note-save", id, "2", "# Offer\n\nTen days.")
		if body, v := words(); v != "3" || !strings.Contains(body, "by train") {
			t.Fatalf("after the refusal: version %s %q", v, body)
		}
		if got := jsonText(long.mustCadenza("open", id)); !strings.Contains(got, "by train") {
			t.Fatalf("open again: %s", got)
		}
		long.mustCadenza("note-save", id, "3", "# Offer\n\nTen days, by train.")
		if body, v := words(); v != "4" || !strings.Contains(body, "Ten days, by train.") {
			t.Errorf("saved: version %s %q", v, body)
		}
		long.mustCadenza("comment", id, "Is @mai coming?")
		seesTheAgentsComment(t, long, mai, id)
	})
}

// The comment stands under the agent's name, for the owner and for whom the
// note is shared with, and lets nobody in.
func seesTheAgentsComment(t *testing.T, long, mai *person, id string) {
	t.Helper()
	if n := len(list(long.ok("GET", "/api/v1/artifacts/"+id+"/sharing", nil), "people")); n != 0 {
		t.Errorf("a comment let %d people in", n)
	}
	long.lets(mai, id, "edit")
	for who, p := range map[string]*person{"the owner": long, "an invited person": mai} {
		replies := list(p.ok("GET", "/api/v1/threads/"+id, nil), "replies")
		if len(replies) != 1 || str(replies[0], "text") != "Is @mai coming?" {
			t.Fatalf("%s sees %v", who, replies)
		}
		by, _ := replies[0]["author"].(obj)
		if str(by, "name") == "" || by["you"] == true || str(by, "name") == "Long Nguyen" {
			t.Errorf("%s sees the comment by %v", who, by)
		}
	}
}
