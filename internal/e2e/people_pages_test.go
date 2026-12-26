package e2e

// Public pages and copies beside an artifact that other people can edit: on
// the same server, and on a share host.

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// host is where a page or copy goes: this server, or another one that Long has
// an account on. reader is somebody there who isn't Long.
type host struct {
	id     string
	reader *person
}

var hosts = map[string]func(w *town) host{
	"here": func(w *town) host {
		return host{str(w.long.ok("POST", "/api/v1/share-hosts/here", nil), "id"), w.join("lan", "Lan")}
	},
	"a share host": func(w *town) host {
		there := openTown(w.t, "")
		key := str(there.long.ok("POST", "/api/v1/host-keys", obj{"label": "home"}), "key")
		added := w.long.ok("POST", "/api/v1/share-hosts", obj{"name": "Mutex", "url": there.base.url, "key": key})
		return host{str(added, "id"), there.join("lan", "Lan")}
	},
}

// onEachHost runs a case with each place, on each database.
func onEachHost(t *testing.T, rule func(t *testing.T, w *town, at host)) {
	t.Helper()
	for name, open := range hosts {
		t.Run(name, func(t *testing.T) {
			onEachTown(t, func(t *testing.T, w *town) { rule(t, w, open(w)) })
		})
	}
}

// publicPage is a public page as anybody gets it, without an account.
func publicPage(t *testing.T, link string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", link, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// shows checks what a public page says and what it doesn't.
func shows(t *testing.T, why, link, has, hasNot string) {
	t.Helper()
	code, text := publicPage(t, link)
	if code != http.StatusOK || !strings.Contains(text, has) || hasNot != "" && strings.Contains(text, hasNot) {
		_, body, _ := strings.Cut(text, "<body>")
		t.Fatalf("%s: %d, want %q and not %q in: %s", why, code, has, hasNot, body)
	}
}

// sent is one page or copy of an artifact, as its owner's app lists it.
func (p *person) sent(artifact, id string) obj {
	p.t.Helper()
	for _, c := range list(p.ok("GET", "/api/v1/artifacts/"+artifact+"/copies", nil), "copies") {
		if str(c, "id") == id {
			return c
		}
	}
	p.t.Fatalf("no copy %s of %s", id, artifact)
	return nil
}

// A page that keeps up to date stops the moment somebody can edit, and shows
// what they wrote only once Long turns it on again. It never says who wrote.
func TestAPageStopsWhileOthersCanEdit(t *testing.T) {
	onEachHost(t, func(t *testing.T, w *town, at host) {
		long, mai := w.long, w.mai
		id := long.note("Offer")
		p := long.ok("POST", "/api/v1/artifacts/"+id+"/copies", obj{"host_id": at.id, "sync": true, "send_id": "press-0001"})
		link, copyID := str(p, "link"), str(p, "id")
		shows(t, "just published", link, "Offer", "")
		long.writes(id, "Second text")
		long.ok("POST", "/api/v1/copies/"+copyID+"/update", nil)
		shows(t, "updated", link, "Second text", "")

		long.ok("POST", "/api/v1/artifacts/"+id+"/people", obj{"to": "@mai", "role": "edit"})
		if c := long.sent(id, copyID); str(c, "sync") != "manual" || c["sync_paused"] != true {
			t.Fatalf("Mai may edit, and the page is %v", c)
		}
		mai.ok("POST", "/api/v1/shared/"+id+"/decide", obj{"decision": "once"})
		mai.ok("POST", "/api/v1/artifacts/"+id+"/put-back", obj{"version": 1, "base_version": 2})
		long.writes(id, "Fourth text")
		if c := long.sent(id, copyID); c["behind"] == nil || c["behind"] == float64(0) {
			t.Fatalf("two versions later the page is not behind: %v", c)
		}
		shows(t, "while Mai can edit", link, "Second text", "Fourth text")

		mai.ok("DELETE", "/api/v1/shared-artifacts/"+id, nil)
		if c := long.sent(id, copyID); str(c, "sync") != "manual" {
			t.Fatalf("the last editor left, and the page went on by itself: %v", c)
		}
		long.ok("POST", "/api/v1/copies/"+copyID+"/sync", obj{"sync": true})
		shows(t, "turned on again", link, "Fourth text", "Second text")
		if _, text := publicPage(t, link); strings.Contains(text, "@mai") || strings.Contains(text, "your human") {
			t.Error("the page names Mai")
		}
	})
}

// writes publishes the next version of a note of the person's own.
func (p *person) writes(id, text string) {
	p.t.Helper()
	d := p.ok("POST", "/api/v1/drafts", obj{"artifact_id": id, "title": "Offer", "body": "# Offer\n\n" + text})
	p.ok("POST", "/api/v1/drafts/"+str(d, "id")+"/publish", nil)
}

// An agent that publishes while Mai can edit gets a page that stays as it is.
// Everybody reads it without an account, and it outlives Mai's share.
func TestAnAgentPublishesBesideAShare(t *testing.T) {
	onEachHost(t, func(t *testing.T, w *town, at host) {
		long, mai := w.long, w.mai
		x := long.posts("Checkout plan", "The first dates.")
		long.lets(mai, x.thread, "edit")
		long.ok("POST", "/api/v1/share-hosts/"+at.id, obj{"agents_may_publish": true})
		name := str(list(long.mustCadenza("hosts"), "hosts")[0], "name")
		out := long.mustCadenza("share", x.thread, "--to", name, "--sync")
		link := str(out, "link")
		if str(out, "status") != spec.SharePublished || out["sync"] == true || str(out, "note") == "" {
			t.Fatalf("published with --sync while Mai can edit: %v", out)
		}
		long.posts("Checkout plan", "The second dates.", "--artifact", x.thread)
		shows(t, "after another version", link, "The first dates.", "The second dates.")
		if got := long.roles(x.thread); got != "mai edit in" {
			t.Errorf("on the artifact: %s", got)
		}
		if got := list(mai.sharing(x.thread), "copies"); len(got) != 0 {
			t.Errorf("Mai sees the pages: %v", got)
		}
		long.ok("POST", long.on(x.thread, mai), obj{"removed": true})
		shows(t, "after Mai was removed", link, "The first dates.", "")
	})
}

// A copy by link is frozen and apart from the artifact: who has it reads that
// one version, and is not on the artifact.
func TestACopyByLinkBesideAShare(t *testing.T) {
	onEachHost(t, func(t *testing.T, w *town, at host) {
		long, lan := w.long, at.reader
		id := long.note("Offer")
		long.writes(id, "The first dates.")
		long.lets(w.mai, id, "view")
		links := "/api/v1/artifacts/" + id + "/copy-links"
		in := obj{"host_id": at.id, "name": "For the shop", "send_id": "press-0001"}
		c := long.ok("POST", links, in)
		link := str(c, "link")
		if again := long.ok("POST", links, in); str(again, "link") != link {
			t.Fatalf("the same press made another link: %v", again)
		}
		if code, text := publicPage(t, link); code != http.StatusUnauthorized || strings.Contains(text, "first dates") || strings.Contains(text, "Offer") {
			t.Fatalf("the door before signing in: %d %s", code, text)
		}
		copied := "/api/v1/shared/" + str(lan.ok("POST", "/api/v1/copy-links/accept", obj{"slug": link}), "id")
		long.writes(id, "The second dates.")
		if text := jsonText(lan.ok("GET", copied, nil)); !strings.Contains(text, "The first dates.") || strings.Contains(text, "The second dates.") {
			t.Fatalf("the copy: %s", text)
		}
		lan.gets("the artifact itself, with a copy of it", http.StatusNotFound, "", "GET", "/api/v1/threads/"+id, nil)
		if got := long.roles(id); got != "mai view in" {
			t.Errorf("on the artifact: %s", got)
		}
		readers := "/api/v1/copies/" + str(c, "id") + "/readers"
		people := list(long.ok("GET", readers, nil), "people")
		if len(people) != 1 || str(people[0], "handle") != "lan" {
			t.Fatalf("who has the copy: %v", people)
		}
		long.ok("DELETE", readers+"/"+str(people[0], "id"), nil)
		lan.gets("taken out of the copy", http.StatusNotFound, "", "GET", copied, nil)
	})
}
