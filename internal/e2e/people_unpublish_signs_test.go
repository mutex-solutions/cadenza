package e2e

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// row is an artifact as a list of the library has it, nil when it isn't there.
func (p *person) row(id, query string) obj {
	p.t.Helper()
	for _, it := range list(p.ok("GET", "/api/v1/library?"+query, nil), "items") {
		if str(it, "id") == id {
			return it
		}
	}
	return nil
}

// signs checks what every list says of an artifact: whether anybody can open
// a public page of it, and whether agents can see it.
func (p *person) signs(why, id string, public, agents bool) {
	p.t.Helper()
	for _, query := range []string{"", "q=Trip"} {
		row := p.row(id, query)
		if got := row["public"] == true; got != public {
			p.t.Errorf("%s: the row (%q) says public %v, want %v", why, query, got, public)
		}
		access, _ := row["access"].(obj)
		if got := access["title_only"] == true || str(access, "mode") != "only_you"; got != agents {
			p.t.Errorf("%s: the row (%q) says agents see it %v, want %v: %v", why, query, got, agents, access)
		}
	}
	if got := p.row(id, "also=public") != nil; got != public {
		p.t.Errorf("%s: listed as public %v, want %v", why, got, public)
	}
	if got := p.ok("GET", "/api/v1/artifacts/"+id+"/access", nil)["unpublished"] == true; got == agents {
		p.t.Errorf("%s: its access says unpublished %v", why, got)
	}
}

// What the library says of a public page and of agents is so after every step
// of Unpublish, Undo and Publish again, also while a second page is open.
func TestUnpublishIsSaidOnEveryList(t *testing.T) {
	onEachHost(t, func(t *testing.T, w *town, at host) {
		long := w.long
		id := long.note("Trip")
		path := "/api/v1/artifacts/" + id
		publish := func(press string) obj {
			return long.ok("POST", path+"/copies", obj{"host_id": at.id, "send_id": press})
		}
		long.signs("a new note", id, false, true)
		one, two := publish("press-0001"), publish("press-0002")
		long.signs("two pages", id, true, true)
		long.ok("POST", "/api/v1/copies/"+str(one, "id")+"", obj{"on": false})
		long.signs("one of two pages off", id, true, true)

		closed := long.ok("POST", path+"/unpublish", nil)
		long.signs("unpublished", id, false, false)
		for _, page := range []obj{one, two} {
			if code, _ := publicPage(t, str(page, "link")); code == http.StatusOK {
				t.Errorf("a page opens after Unpublish: %d", code)
			}
		}
		var open []string
		for _, c := range list(closed, "closed") {
			open = append(open, str(c, "id"))
		}
		long.ok("POST", path+"/publish", obj{"open": open})
		long.signs("Undo", id, true, true)
		shows(t, "Undo", str(two, "link"), "Trip", "")

		long.ok("POST", path+"/unpublish", obj{"keep_pages": true})
		long.signs("the Undo of Publish again", id, true, false)
		long.ok("POST", path+"/unpublish", nil)
		long.ok("POST", path+"/publish", nil)
		long.signs("published again", id, false, true)

		// A page with an end: the row says until when it holds.
		end := time.Now().Add(time.Hour).UnixMilli()
		long.ok("POST", "/api/v1/copies/"+str(one, "id")+"", obj{"on": true, "ends_at": end})
		if row := long.row(id, ""); row["public_until"] != float64(end) {
			t.Errorf("the page ends at %d, the row says %v", end, row["public_until"])
		}
		long.ok("POST", "/api/v1/copies/"+str(two, "id")+"", obj{"on": true})
		if row := long.row(id, ""); row["public_until"] != nil {
			t.Errorf("the other page has no end, the row says %v", row["public_until"])
		}
	})
}

// A page an admin takes down after a report is not public in the owner's lists,
// before Share is opened, and is again once the admin restores it.
func TestATakedownIsSaidOnEveryList(t *testing.T) {
	onEachTown(t, func(t *testing.T, w *town) {
		mai := w.mai
		id := mai.note("Trip")
		here := str(mai.ok("POST", "/api/v1/share-hosts/here", nil), "id")
		page := mai.ok("POST", "/api/v1/artifacts/"+id+"/copies", obj{"host_id": here, "send_id": "press-0001"})
		link := str(page, "link")
		mai.signs("published", id, true, true)
		rep := str(mai.ok("POST", "/api/v1/reports", obj{"url": link, "reason": "phishing", "name": "Bao",
			"email": "bao@example.com", "details": "asks for passwords"}), "id")
		mai.signs("reported", id, true, true)
		w.long.ok("POST", "/api/v1/reports/"+rep+"/decide", obj{"action": "disable"})
		if code, _ := publicPage(t, link); code == http.StatusOK {
			t.Errorf("the page opens after the takedown: %d", code)
		}
		mai.signs("taken down", id, false, true)
		if got := str(mai.sent(id, str(page, "id")), "state"); got != "taken_down" {
			t.Errorf("Share says %q", got)
		}
		w.long.ok("POST", "/api/v1/reports/"+rep+"/decide", obj{"action": "restore"})
		mai.signs("restored", id, true, true)
		shows(t, "restored", link, "Trip", "")
	})
}

// After Unpublish nobody without rights reads anything: not a stranger, not
// another account, not the owner's own agents.
func TestNobodyWithoutRightsReadsAfterUnpublish(t *testing.T) {
	onEachHost(t, func(t *testing.T, w *town, at host) {
		long, mai := w.long, w.mai
		id := long.note("Trip")
		path := "/api/v1/artifacts/" + id
		page := long.ok("POST", path+"/copies", obj{"host_id": at.id, "send_id": "press-0001"})
		link := str(page, "link")
		long.ok("POST", path+"/access", obj{"rule": "agents"})
		if out, code := long.cadenza("open", id, "--reason", "the plan"); code != 0 {
			t.Fatalf("the agent can't read it before: exit %d: %s", code, out)
		}
		long.ok("POST", path+"/unpublish", nil)
		if code, text := publicPage(t, link); code != http.StatusForbidden || strings.Contains(text, "Trip") {
			t.Errorf("the page answers a stranger %d", code)
		}
		mai.gets("another account", http.StatusNotFound, "", "GET", "/api/v1/threads/"+id, nil)
		if mai.lists(id) || mai.row(id, "q=Trip") != nil {
			t.Error("another account finds it")
		}
		long.theirAgentIsOut(id)
	})
}
