package e2e

import (
	"net/http"
	"strings"
	"testing"
)

// decides reports a link and has this server's admin decide on it.
func (w *town) decides(link string) (decide func(action string)) {
	w.t.Helper()
	report := str(w.mai.ok("POST", "/api/v1/reports", obj{"url": link, "reason": "phishing", "name": "Bao",
		"email": "bao@example.com", "details": "asks for passwords"}), "id")
	return func(action string) {
		w.t.Helper()
		w.long.ok("POST", "/api/v1/reports/"+report+"/decide", obj{"action": action})
	}
}

// Unpublish holds for a share link that an admin had taken down, also once the
// admin restores it.
func TestUnpublishHoldsForAShareLinkRestoredLater(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		owner, next := w.join("oanh", "Oanh"), w.join("lan", "Lan")
		at := "/api/v1/artifacts/" + owner.note("Trip")
		link := owner.ok("POST", at+"/links", obj{"role": "view", "send_id": "press-0001"})
		decide := w.decides(w.base.url + "/l/" + str(link, "id"))
		decide("disable")
		owner.ok("POST", at+"/unpublish", nil)
		decide("restore")
		next.gets("restored after Unpublish", http.StatusNotFound, "off", "POST", "/api/v1/share-links/accept", obj{"token": str(link, "address")})
	})
}

// The same for the link of a copy, whose owner's server knows of the takedown.
func TestUnpublishHoldsForACopysLinkRestoredLater(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		there := openTown(t, "")
		key := str(there.long.ok("POST", "/api/v1/host-keys", obj{"label": "home"}), "key")
		host := str(w.long.ok("POST", "/api/v1/share-hosts", obj{"name": "Mutex", "url": there.base.url, "key": key}), "id")
		next := there.join("lan", "Lan")
		at := "/api/v1/artifacts/" + w.long.note("Trip")
		link := w.long.ok("POST", at+"/copy-links", obj{"host_id": host, "send_id": "press-0001"})
		decide := there.decides(str(link, "link"))
		decide("disable")
		w.long.ok("GET", "/api/v1/copies/"+str(link, "id")+"/readers", nil)
		w.long.ok("POST", at+"/unpublish", nil)
		decide("restore")
		next.gets("restored after Unpublish", http.StatusNotFound, "off", "POST", "/api/v1/copy-links/accept", obj{"slug": str(link, "link")})
	})
}

// After Unpublish a link for one person lets nobody in, as any other link:
// also not who came by it and left.
func TestUnpublishClosesAUsedLinkForOnePerson(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		id := w.long.note("Trip")
		at := "/api/v1/artifacts/" + id
		link := w.long.ok("POST", at+"/links", obj{"role": "view", "one_person": true, "send_id": "press-0001"})
		token := obj{"token": str(link, "address")}
		w.mai.ok("POST", "/api/v1/share-links/accept", token)
		w.mai.ok("DELETE", "/api/v1/shared-artifacts/"+id, nil)
		w.long.ok("POST", at+"/unpublish", nil)
		w.mai.gets("left, then unpublished", http.StatusNotFound, "off", "POST", "/api/v1/share-links/accept", token)
		w.mai.out("after Unpublish", id)
	})
}

// Nor does the link in an emailed invitation let back in who came by it and
// left. Undo opens it again.
func TestUnpublishClosesAUsedInvitation(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		owner, guest := w.join("oanh", "Oanh"), w.join("lan", "Lan")
		id := owner.note("Trip")
		at := "/api/v1/artifacts/" + id
		owner.ok("POST", at+"/people", obj{"to": "lan@acme.dev", "role": "view"})
		page, _ := w.mail.find(t, "lan@acme.dev", inviteLink)
		token := obj{"token": page[strings.LastIndex(page, "/")+1:]}
		guest.ok("POST", "/api/v1/share-links/accept", token)
		guest.ok("DELETE", "/api/v1/shared-artifacts/"+id, nil)
		closed := owner.ok("POST", at+"/unpublish", nil)["closed_links"]
		guest.gets("left, then unpublished", http.StatusNotFound, "off", "POST", "/api/v1/share-links/accept", token)
		guest.out("after Unpublish", id)
		owner.ok("POST", at+"/publish", obj{"open": closed})
		guest.ok("POST", "/api/v1/share-links/accept", token)
		guest.opens(id)
	})
}
