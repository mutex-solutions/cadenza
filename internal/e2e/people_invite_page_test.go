package e2e

import (
	"regexp"
	"strings"
	"testing"
)

var inviteLink = regexp.MustCompile(`(https?://\S+/invites/cz_in_[\w-]+)\s`)

// The invitation page names nobody whose account an admin suspended.
func TestAnInvitationPageOfASuspendedSender(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		sender := w.join("oanh", "Oanh")
		sender.ok("POST", "/api/v1/artifacts/"+sender.note("Trip")+"/people", obj{"to": "new@acme.dev", "role": "view"})
		page, _ := w.mail.find(t, "new@acme.dev", inviteLink)
		shows(t, "before", page, "Oanh", "Trip")
		var account string
		for _, a := range list(w.long.ok("GET", "/api/v1/accounts", nil), "accounts") {
			if strings.Contains(jsonText(a), "oanh@acme.dev") {
				account = str(a, "id")
			}
		}
		w.long.ok("POST", "/api/v1/accounts/"+account+"/suspend", obj{"suspended": true})
		if _, text := publicPage(t, page); strings.Contains(strings.ToLower(text), "oanh") {
			t.Error("the page still names the suspended sender")
		}
	})
}

// The invitation page says of the sender's name what the email says.
func TestAnInvitationPageNamesTheSenderAsItsEmail(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		sender := w.join("oanh", "Oanh of acme.example")
		sender.ok("POST", "/api/v1/artifacts/"+sender.note("Trip")+"/people", obj{"to": "new@acme.dev", "role": "view"})
		page, email := w.mail.find(t, "new@acme.dev", inviteLink)
		if strings.Contains(email, "acme.example") {
			t.Fatalf("the email has the name: %s", email)
		}
		shows(t, "the page", page, "@oanh", "acme.example")
	})
}

// Nor who took the invitation back: it brings nothing any more.
func TestAnInvitationPageOfAnInvitationTakenBack(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		id := w.long.note("Trip")
		w.long.ok("POST", "/api/v1/artifacts/"+id+"/people", obj{"to": "new@acme.dev", "role": "view"})
		page, _ := w.mail.find(t, "new@acme.dev", inviteLink)
		link := str(list(w.long.sharing(id), "people")[0], "link_id")
		w.long.ok("POST", "/api/v1/artifacts/"+id+"/people/"+link, obj{"removed": true})
		if _, text := publicPage(t, page); strings.Contains(text, "Long Nguyen") {
			t.Error("the page still names the sender")
		}
	})
}
