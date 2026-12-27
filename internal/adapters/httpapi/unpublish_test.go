package httpapi_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An app from before v0.3.14 sends neither call a body: its Unpublish closes the
// public page too, and its Publish again leaves it closed.
func TestAnOlderAppsUnpublishClosesThePublicPage(t *testing.T) {
	w := newTogether(t)
	var d spec.DraftOutput
	w.mustCall(t, "POST", "/api/v1/drafts", w.anaToken, spec.DraftInput{Title: "Plan", Body: "Prices"}, &d)
	var note spec.PublishOutput
	w.mustCall(t, "POST", "/api/v1/drafts/"+d.ID+"/publish", w.anaToken, nil, &note)
	var host spec.ShareHost
	w.mustCall(t, "POST", "/api/v1/share-hosts/here", w.anaToken, nil, &host)
	artifact := "/api/v1/artifacts/" + note.ArtifactID
	var page spec.SentCopy
	w.mustCall(t, "POST", artifact+"/copies", w.anaToken, spec.PublishInput{HostID: host.ID}, &page)
	copies := func() spec.SentCopy {
		t.Helper()
		var out spec.SentCopyList
		w.mustCall(t, "GET", artifact+"/copies", w.anaToken, nil, &out)
		if len(out.Copies) != 1 || out.Copies[0].Link != page.Link {
			t.Fatalf("copies: %+v", out)
		}
		return out.Copies[0]
	}

	if code, _ := w.call(t, "POST", artifact+"/unpublish", w.maiToken, nil, nil); code != http.StatusNotFound || copies().Off {
		t.Fatalf("somebody else's Unpublish answers %d", code)
	}
	// A page elsewhere can only post text: what it sends is still refused.
	req, err := http.NewRequest("POST", w.srv.URL+artifact+"/unpublish", strings.NewReader("{}"))
	w.must(t, err)
	req.Header.Set("Authorization", "Bearer "+w.anaToken)
	req.Header.Set("Content-Type", "text/plain")
	res, err := http.DefaultClient.Do(req)
	w.must(t, err)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusBadRequest || copies().Off {
		t.Fatalf("a body that is not JSON answers %d", res.StatusCode)
	}
	var link spec.ShareLink
	w.mustCall(t, "POST", artifact+"/links", w.anaToken, spec.ShareLinkInput{Role: spec.RoleView, SendID: "press-open"}, &link)
	var closed spec.UnpublishOutput
	w.mustCall(t, "POST", artifact+"/unpublish", w.anaToken, nil, &closed)
	if !copies().Off || len(closed.Closed) != 1 || closed.Closed[0].ID != page.ID || closed.Closed[0].Host == "" {
		t.Fatalf("the page is off: %v; the answer: %+v", copies().Off, closed)
	}
	if !slices.Equal(closed.ClosedLinks, []string{link.ID}) {
		t.Errorf("closed links: %v, want the open link", closed.ClosedLinks)
	}
	var again spec.PublishAgainOutput
	w.mustCall(t, "POST", artifact+"/publish", w.anaToken, nil, &again)
	if !copies().Off || again != (spec.PublishAgainOutput{PagesOff: 1, LinksOff: 1}) {
		t.Fatalf("published again, the page is off: %v; the answer: %+v", copies().Off, again)
	}
	w.mustCall(t, "POST", artifact+"/publish", w.anaToken, spec.PublishAgainInput{Open: []string{page.ID}}, &again)
	if copies().Off {
		t.Fatal("the page an Undo names stays off")
	}
}
