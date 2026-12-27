package e2e

import (
	"net/http"
	"testing"
)

// The calls without a body are those of an older app. Only Undo sends back
// the list from Unpublish, and it never includes a link already off.
func TestUnpublishStopsNewPeopleByLink(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		owner, reader, next := w.long, w.mai, w.join("lan", "Lan")
		id := owner.note("Trip")
		at := "/api/v1/artifacts/" + id
		makeLink := func(press string) obj { return owner.ok("POST", at+"/links", obj{"role": "view", "send_id": press}) }
		old := makeLink("press-old")
		owner.ok("POST", "/api/v1/share-links/"+str(old, "id"), obj{"on": false})
		link := makeLink("press-new")
		token := obj{"token": str(link, "address")}
		const accept = "/api/v1/share-links/accept"
		here := owner.ok("POST", "/api/v1/share-hosts/here", nil)
		copyLink := owner.ok("POST", at+"/copy-links", obj{"host_id": str(here, "id"), "send_id": "press-copy"})
		const take = "/api/v1/copy-links/accept"
		slug := obj{"slug": str(copyLink, "link")}
		reader.ok("POST", accept, token)
		closed := owner.ok("POST", at+"/unpublish", nil)
		reader.opens(id)
		next.gets("unpublished copy", http.StatusNotFound, "off", "POST", take, slug)
		next.gets("unpublished", http.StatusNotFound, "off", "POST", accept, token)
		owner.ok("POST", at+"/publish", nil)
		next.gets("copy published again", http.StatusNotFound, "off", "POST", take, slug)
		next.gets("published again", http.StatusNotFound, "off", "POST", accept, token)
		owner.ok("POST", at+"/publish", obj{"open": closed["closed_links"]})
		next.gets("already off", http.StatusNotFound, "off", "POST", accept, obj{"token": str(old, "address")})
		next.ok("POST", take, slug)
		next.ok("POST", accept, token)
	})
}
