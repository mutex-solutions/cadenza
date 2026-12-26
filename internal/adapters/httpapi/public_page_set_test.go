package httpapi_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A page on another server that its owner switches off says so to a visitor,
// closes its files and offers Remove link to the account that holds it; its
// name never reaches that server.
func TestAPageOnAnotherServerIsSwitchedOff(t *testing.T) {
	w := newWorld(t)
	var pub, set spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID, Name: "Secret customer"}, &pub)
	at := "/api/v1/copies/" + pub.ID
	if _, body := w.page(t, pub.Link, ""); !strings.Contains(body, "Public page · read-only") {
		t.Errorf("an open page doesn't say what it is: %s", body)
	}
	w.home.mustCall(t, "POST", at, w.owner, spec.CopySetInput{On: new(false)}, &set)
	if !set.Off || set.Name != "Secret customer" || set.Link != pub.Link {
		t.Fatalf("switched off: %+v", set)
	}
	code, body := w.page(t, pub.Link, "")
	if code != http.StatusForbidden || !strings.Contains(body, "This page is closed") || !strings.Contains(body, "Ask the person who gave you the address.") || strings.Contains(body, "Checkout redesign") ||
		strings.Contains(body, "/remove") {
		t.Errorf("a visitor gets %d: %s", code, body)
	}
	if got := fileBytes(t, w.host.srv.URL+strings.TrimPrefix(pub.Link, w.host.BaseURL)+"/files/"+w.file.SHA256); got == "pixels" {
		t.Error("a file of the page still opens")
	}
	if _, body := w.page(t, pub.Link, w.ana); !strings.Contains(body, "/remove") || strings.Contains(body, "Secret customer") {
		t.Errorf("its account gets: %s", body)
	}
	if _, body := w.page(t, pub.Link, w.bao); strings.Contains(body, "/remove") {
		t.Error("another account is offered Remove link")
	}
}

// A page on another server moves to a new address once, however often the same
// link is replaced, and the app learns what that server is able to do.
func TestAPageOnAnotherServerMovesOnce(t *testing.T) {
	w := newWorld(t)
	var pub, moved spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID, Name: "Secret customer"}, &pub)
	at := "/api/v1/copies/" + pub.ID
	w.home.mustCall(t, "POST", at+"/renew", w.owner, spec.CopyRenewInput{Link: pub.Link}, &moved)
	if code, body := w.page(t, pub.Link, ""); code != http.StatusNotFound || strings.Contains(body, "switched off") {
		t.Errorf("the old address answers %d: %s", code, body)
	}
	var again spec.SentCopy
	w.home.mustCall(t, "POST", at+"/renew", w.owner, spec.CopyRenewInput{Link: pub.Link}, &again)
	if again.Link != moved.Link {
		t.Errorf("asked again: %s, want %s", again.Link, moved.Link)
	}
	var can spec.ShareHostCan
	w.home.mustCall(t, "GET", "/api/v1/share-hosts/"+w.hostID+"/can", w.owner, nil, &can)
	if !can.SetPages || !can.Tell || !can.MatchEmail {
		t.Errorf("the host can %+v", can)
	}
	if code, body := w.page(t, moved.Link, ""); code != http.StatusOK || strings.Contains(body, "Secret customer") {
		t.Errorf("the new address answers %d", code)
	}
}

// Somebody told about a page through another server finds it there, only in
// an app that asks for pages, and opens it like a copy.
func TestAPageOnAnotherServerIsToldToSomebodyThere(t *testing.T) {
	w := newWorld(t)
	var pub spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID, Name: "Secret customer"}, &pub)
	var told spec.PageTold
	w.home.mustCall(t, "POST", "/api/v1/copies/"+pub.ID+"/tell", w.owner, spec.PageTellInput{To: "@bao"}, &told)
	if told.To != "@bao" || told.State != "sent" {
		t.Errorf("told: %+v", told)
	}
	var old, all spec.SharedList
	w.host.mustCall(t, "GET", "/api/v1/shared", w.bao, nil, &old)
	w.host.mustCall(t, "GET", "/api/v1/shared?pages=true", w.bao, nil, &all)
	if len(old.Items) != 0 || len(all.Items) != 1 || all.Items[0].What != "page" || all.Items[0].State != "request" || all.Items[0].Title != "" {
		t.Fatalf("an old app gets %+v, a new one %+v", old, all)
	}
	at := "/api/v1/shared/" + all.Items[0].ID
	w.host.mustCall(t, "POST", at+"/decide", w.bao, map[string]any{"decision": "once"}, nil)
	var opened spec.SharedCopy
	w.host.mustCall(t, "GET", at, w.bao, nil, &opened)
	if opened.Item.What != "page" || opened.Item.Link != pub.Link || opened.Content.Title != "Checkout redesign" {
		t.Errorf("opened: %+v", opened.Item)
	}
	code, _ := w.home.call(t, "POST", "/api/v1/copies/"+pub.ID+"/tell", w.owner, spec.PageTellInput{To: "@nobody"}, nil)
	if code != http.StatusNotFound {
		t.Errorf("telling nobody answers %d", code)
	}
}

// Agents are not let in to the calls that set and renew a page, nor strangers.
func TestOnlyAPersonSetsAPage(t *testing.T) {
	w := newWorld(t)
	pub := w.publishChecked(t)
	for _, path := range []string{"", "/renew", "/tell"} {
		for who, token := range map[string]string{"an agent": w.agent, "nobody": ""} {
			in := map[string]any{"on": false}
			if path == "/tell" {
				in = map[string]any{"to": "@bao"}
			}
			code, _ := w.home.call(t, "POST", "/api/v1/copies/"+pub.ID+path, token, in, nil)
			if code != http.StatusUnauthorized && code != http.StatusForbidden {
				t.Errorf("%s calling %q gets %d", who, path, code)
			}
		}
	}
	if code, _ := w.page(t, pub.Link, ""); code != http.StatusOK {
		t.Errorf("the page answers %d", code)
	}
}

// A host that sends no email says so, and the sender hears it with the first
// answer and again when it asks after a lost one.
func TestAHostSaysThatItSendsNoEmail(t *testing.T) {
	w := newWorld(t)
	w.host.Mail.Off = true
	var can spec.ShareHostCan
	w.home.mustCall(t, "GET", "/api/v1/share-hosts/"+w.hostID+"/can", w.owner, nil, &can)
	if !can.NoMail {
		t.Errorf("the host can %+v", can)
	}
	for n := range 2 {
		var sent spec.SentCopy
		w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/send", w.owner, spec.SendInput{HostID: w.hostID, To: "@bao", SendID: "send-0001"}, &sent)
		if !sent.NoMail {
			t.Errorf("answer %d: %+v", n+1, sent)
		}
	}
}

// A CLI and an app from before pages had an end make them as they always did:
// open, without an end. What a newer app sets on such a page holds.
func TestAPageAnOlderCLIOrAppMakesNeverEnds(t *testing.T) {
	w := newWorld(t)
	for who, publish := range map[string]func() (int, jsonObj){
		"the CLI": func() (int, jsonObj) { return w.share(t, w.agent, w.thread, nil) },
		"the app": func() (int, jsonObj) {
			return w.home.raw(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, jsonObj{"host_id": w.hostID, "sync": false})
		},
	} {
		code, out := publish()
		wantStatus(t, who, code, out, http.StatusOK, http.StatusCreated)
		link, _ := out["link"].(string)
		var list spec.SentCopyList
		w.home.mustCall(t, "GET", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, nil, &list)
		i := slices.IndexFunc(list.Copies, func(c spec.SentCopy) bool { return c.Link == link })
		if link == "" || i < 0 {
			t.Fatalf("%s: %q is not in the list %+v", who, link, list.Copies)
		}
		if c := list.Copies[i]; c.State != spec.CopyPublic || c.EndsAt != 0 || c.Off || c.Ended || c.Name != "" {
			t.Errorf("%s made %+v", who, c)
		}
		ends := time.Now().Add(time.Hour).UnixMilli()
		var set spec.SentCopy
		w.home.mustCall(t, "POST", "/api/v1/copies/"+list.Copies[i].ID, w.owner, spec.CopySetInput{On: new(false), EndsAt: &ends}, &set)
		if !set.Off || set.EndsAt != ends || set.Link != link {
			t.Errorf("%s, then set: %+v", who, set)
		}
		if code, _ := w.page(t, link, ""); code != http.StatusForbidden {
			t.Errorf("%s, switched off, answers %d", who, code)
		}
	}
}
