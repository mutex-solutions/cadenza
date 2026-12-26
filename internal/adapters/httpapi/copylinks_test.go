package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A copy by link over the real API of both servers: made at home, accepted on
// the host, who accepted read back at home, and one person taken out.
func TestCopyLinkBetweenTwoServers(t *testing.T) {
	w := newWorld(t)
	var can spec.ShareHostCan
	w.home.mustCall(t, "GET", "/api/v1/share-hosts/"+w.hostID+"/can", w.owner, nil, &can)
	if !can.CopyLinks {
		t.Fatalf("the host says it can %+v", can)
	}
	in := spec.CopyLinkInput{HostID: w.hostID, SendID: "press-0001", Name: "Team"}
	var c, again spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copy-links", w.owner, in, &c)
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copy-links", w.owner, in, &again)
	if c.Audience != spec.AudienceLink || again.Link != c.Link || again.ID != c.ID {
		t.Fatalf("made %+v, asked again %+v", c, again)
	}
	slug := c.Link[strings.LastIndex(c.Link, "/")+1:]
	var bao, chis spec.SharedItem
	w.host.mustCall(t, "POST", "/api/v1/copy-links/accept", w.bao, spec.CopyLinkAcceptInput{Slug: slug}, &bao)
	w.host.mustCall(t, "POST", "/api/v1/copy-links/accept", w.chi, spec.CopyLinkAcceptInput{Slug: c.Link}, &chis)
	if bao.State != spec.ShareAccepted || bao.ID != chis.ID {
		t.Fatalf("accepted %+v and %+v", bao, chis)
	}
	readers := "/api/v1/copies/" + c.ID + "/readers"
	if body := w.home.answer(t, "GET", readers, w.owner); strings.Contains(body, "@") || !strings.Contains(body, `"handle":"bao"`) {
		t.Errorf("who accepted: %s, want handles and no email", body)
	}
	var list spec.CopyReaders
	w.home.mustCall(t, "GET", readers, w.owner, nil, &list)
	if len(list.People) != 2 {
		t.Fatalf("accepted by %+v", list)
	}
	for _, p := range list.People {
		if p.Handle == "bao" {
			w.home.mustCall(t, "DELETE", readers+"/"+p.ID, w.owner, nil, nil)
		}
	}
	if code, _ := w.host.call(t, "GET", "/api/v1/shared/"+bao.ID, w.bao, nil, nil); code != http.StatusNotFound {
		t.Errorf("Bao, taken out, opens it: %d", code)
	}
	w.host.mustCall(t, "GET", "/api/v1/shared/"+bao.ID, w.chi, nil, nil)
	w.home.mustCall(t, "GET", readers, w.owner, nil, &list)
	if len(list.People) != 1 || list.People[0].Handle != "chi" {
		t.Errorf("accepted by %+v, want Chi", list)
	}
}

// The key of another server finds nothing under a copy's id.
func TestCopyStatusIsForTheKeyThatMadeTheCopy(t *testing.T) {
	w := newWorld(t)
	var c spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copy-links", w.owner, spec.CopyLinkInput{HostID: w.hostID, SendID: "press-0001"}, &c)
	var bao spec.SharedItem
	w.host.mustCall(t, "POST", "/api/v1/copy-links/accept", w.bao, spec.CopyLinkAcceptInput{Slug: c.Link}, &bao)
	var other spec.HostKeyOutput
	w.host.mustCall(t, "POST", "/api/v1/host-keys", w.bao, spec.HostKeyInput{Label: "Bao's server"}, &other)
	for method, path := range map[string]string{"GET": "/status", "POST": "/recipients/" + kernel.NewID("o") + "/remove"} {
		if code, _ := w.host.call(t, method, "/api/v1/incoming/copies/"+bao.ID+path, other.Key, nil, nil); code != http.StatusNotFound {
			t.Errorf("%s %s with another key: %d", method, path, code)
		}
	}
}
