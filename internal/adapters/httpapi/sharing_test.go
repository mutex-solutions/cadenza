package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/adapters/publicpage"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Sharing across two servers and three accounts, over real HTTP, as the real
// server mounts the API and the public pages.

// world is two servers: Home, private, where an agent works; and Mutex, a
// share host with three accounts. Ana made the host key Home publishes
// with, so on Mutex what Home sends comes from Ana. Bao and Chi are people
// Ana sends to.
type world struct {
	home, host     *harness
	owner          string // Home's owner
	ownerID        kernel.OwnerID
	agent          string // an agent session on Home
	ana, bao, chi  string // tokens on Mutex
	anaID          kernel.OwnerID
	baoID, chiID   kernel.OwnerID
	hostID, thread string
	file           media.FileRef
}

// serveFiles serves an Env's files over real HTTP so the other server can read them.
func serveFiles(t *testing.T, e *testkit.Env) {
	fs := httptest.NewServer(e.Blobs.Handler())
	t.Cleanup(fs.Close)
	e.Blobs.URL = fs.URL
}

func hostHarness(t *testing.T) *harness {
	e := testkit.New(t)
	serveFiles(t, e)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	api := httpapi.New(httpapi.Deps{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts, Library: e.Library, Sharing: e.Sharing,
		Permission: e.Permission, Files: e.Files, Catalog: e.Catalog, Notify: e.Notify, FileShare: e.FileShare, Links: e.Links,
		Legal: e.Legal, Events: e.Store.Events(), Bus: e.Bus, Clock: kernel.SystemClock{}, Log: log, Version: "test",
		MinCLIVersion: "0.1.0", PageOrigins: []string{e.BaseURL}})
	pages := publicpage.New(publicpage.Deps{Sharing: e.Sharing, Access: e.Access, Accounts: e.Accounts, Signin: e.Signin,
		Log: log, LastChange: e.Bus.Released, Cookie: httpapi.CookieName, SigninCookie: httpapi.BindingCookieName,
		FileOrigins: []string{e.Blobs.URL},
		PublicURL:   e.BaseURL})
	mux := http.NewServeMux()
	mux.Handle("/api/v1/", api)
	for _, p := range []string{"/p/", "/s/", "/invites/", "/invite/"} {
		mux.Handle(p, pages)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &harness{Env: e, srv: srv}
}

func newWorld(t *testing.T) *world {
	w := &world{home: newHarness(t), host: hostHarness(t)}
	serveFiles(t, w.home.Env)
	_, w.owner = w.home.Owner(t)
	w.anaID, w.ana = w.host.Person(t, "ana")
	w.baoID, w.bao = w.host.Person(t, "bao")
	w.chiID, w.chi = w.host.Person(t, "chi")

	var key spec.HostKeyOutput
	w.host.mustCall(t, "POST", "/api/v1/host-keys", w.ana, spec.HostKeyInput{Label: "Home"}, &key)
	var h spec.ShareHost
	w.home.mustCall(t, "POST", "/api/v1/share-hosts", w.owner, spec.ShareHostInput{URL: w.host.srv.URL, Name: "Mutex", Key: key.Key}, &h)
	w.hostID = h.ID

	var actor library.Actor
	w.agent, actor = w.home.Session(t, w.home.Machine(t, "vm0"), "agent-1")
	w.ownerID = actor.Owner
	w.file = w.home.UploadAs(t, actor, "after.png", media.TypePNG, []byte("pixels"))
	w.thread = w.post(t, "Checkout redesign", "")
	return w
}

func (w *world) post(t *testing.T, title, thread string) string {
	in := spec.ShowInput{Title: title, Summary: "Promo field **stays**", ThreadID: thread, RetryID: kernel.NewID("r"),
		Attachments: []spec.Attachment{{File: &w.file}}}
	var out spec.ShowOutput
	w.home.mustCall(t, "POST", "/api/v1/posts", w.agent, in, &out)
	return out.ThreadID
}

func (w *world) page(t *testing.T, link, cookie string) (int, string) {
	req, _ := http.NewRequest("GET", w.host.srv.URL+strings.TrimPrefix(link, w.host.BaseURL), nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: httpapi.CookieName, Value: cookie, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode == http.StatusOK && !strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Errorf("page %s without the strict policy: %q", link, res.Header.Get("Content-Security-Policy"))
	}
	if res.Header.Get("X-Robots-Tag") == "" || !strings.Contains(string(b), `name="robots" content="noindex`) {
		t.Errorf("page %s may be indexed", link)
	}
	return res.StatusCode, string(b)
}

func fileBytes(t *testing.T, u string) string {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func (w *world) publishChecked(t *testing.T) spec.SentCopy {
	t.Helper()
	var pub spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID}, &pub)
	if pub.State != spec.CopyPublic || !strings.Contains(pub.Link, "/p/") || pub.Version != 1 {
		t.Fatalf("published: %+v", pub)
	}
	code, body := w.page(t, pub.Link, "")
	// The only scripts are the page's own: its post data and the viewer.
	scripts := strings.NewReplacer(`<script type="application/json" id="cz-post">`, "", `<script src="/viewer/viewer-page.js" defer>`, "").Replace(body)
	if code != http.StatusOK || !strings.Contains(body, "Checkout redesign") || !strings.Contains(body, "Promo field") ||
		strings.Contains(scripts, "<script") {
		t.Fatalf("public page %d: %s", code, body)
	}
	if report := `href="/report?url=` + url.QueryEscape(pub.Link) + `&amp;version=1"`; !strings.Contains(body, report) {
		t.Fatalf("the public page lacks %s: %s", report, body)
	}
	if got := fileBytes(t, w.host.srv.URL+strings.TrimPrefix(pub.Link, w.host.BaseURL)+"/files/"+w.file.SHA256); got != "pixels" {
		t.Fatalf("the copy's file was copied to the host: %q", got)
	}
	return pub
}

// A public copy is frozen: the original moving on or being hidden never
// changes it; Update copy moves it on.
func TestPublicCopyIsFrozenUntilYouUpdateIt(t *testing.T) {
	w := newWorld(t)
	pub := w.publishChecked(t)
	w.post(t, "Round 2", w.thread)
	if err := w.home.Permission.SetArtifactAccess(context.Background(), w.ownerID, w.thread, permission.ArtifactAccessInput{Hidden: true}); err != nil {
		t.Fatal(err)
	}
	var copies spec.SentCopyList
	w.home.mustCall(t, "GET", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, nil, &copies)
	if len(copies.Copies) != 1 || copies.Copies[0].Behind != 1 {
		t.Fatalf("the copy is one version behind: %+v", copies)
	}
	if _, body := w.page(t, pub.Link, ""); !strings.Contains(body, "Version 1") {
		t.Fatalf("the copy changed on its own: %s", body)
	}
	w.home.mustCall(t, "POST", "/api/v1/copies/"+pub.ID+"/update", w.owner, nil, &pub)
	if _, body := w.page(t, pub.Link, ""); pub.Behind != 0 || !strings.Contains(body, "Version 2") ||
		!strings.Contains(body, `&amp;version=2"`) {
		t.Fatalf("updated %+v: %s", pub, body)
	}
}

// Keep up to date pushes each new version; Home forgetting the host leaves
// the copy there.
func TestKeepInSyncAndForgettingTheHost(t *testing.T) {
	w := newWorld(t)
	var pub spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID}, &pub)
	w.home.mustCall(t, "POST", "/api/v1/copies/"+pub.ID+"/sync", w.owner, spec.CopySyncInput{Sync: true}, nil)
	w.post(t, "Round 3", w.thread)
	if n, err := w.home.Sharing.SyncDue(context.Background()); err != nil || n != 1 {
		t.Fatalf("keep in sync: %d %v", n, err)
	}
	if _, body := w.page(t, pub.Link, ""); !strings.Contains(body, "Version 2") {
		t.Fatalf("kept in sync: %s", body)
	}

	w.home.mustCall(t, "DELETE", "/api/v1/share-hosts/"+w.hostID, w.owner, nil, nil)
	if code, _ := w.page(t, pub.Link, ""); code != http.StatusOK {
		t.Fatalf("forgetting the host removed the copy: %d", code)
	}
}

// An agent's send through a source to a handle nobody has there closes when
// the owner allows it: the source names the reason over HTTP.
func TestSendToNobodyThroughASourceCloses(t *testing.T) {
	w := newWorld(t)
	var asked spec.AgentShareOutput
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/share", w.agent, spec.AgentShareInput{ToPerson: "@nobody", Host: w.hostID}, &asked)
	if asked.Status != spec.ShareWaiting {
		t.Fatalf("asked: %+v", asked)
	}
	code, e := w.home.call(t, "POST", "/api/v1/publish-requests/"+asked.RequestID+"/decide", w.owner, spec.PublishDecisionInput{Decision: "allow"}, nil)
	if code != http.StatusNotFound || e.Reason != kernel.ReasonNobody {
		t.Fatalf("allow: %d %+v", code, e)
	}
	var open spec.PublishRequestList
	w.home.mustCall(t, "GET", "/api/v1/publish-requests", w.owner, nil, &open)
	if len(open.Requests) != 0 {
		t.Fatalf("the request still waits: %+v", open.Requests)
	}
}

// Removing a copy is its own action, and only the server that made it can.
func TestRemovingACopyTakesThePageDown(t *testing.T) {
	w := newWorld(t)
	var pub spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID}, &pub)

	var other spec.HostKeyOutput
	w.host.mustCall(t, "POST", "/api/v1/host-keys", w.bao, spec.HostKeyInput{}, &other)
	slug := pub.Link[strings.LastIndex(pub.Link, "/")+1:]
	c, err := w.host.Sharing.PublicCopy(context.Background(), slug)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := w.host.call(t, "DELETE", "/api/v1/incoming/copies/"+c.ID, other.Key, nil, nil); code != http.StatusNotFound {
		t.Fatalf("another key removed the copy: %d", code)
	}
	if code, _ := w.host.call(t, "DELETE", "/api/v1/incoming/copies/"+c.ID, w.bao, nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("a sign-in removed the copy: %d", code)
	}
	w.home.mustCall(t, "DELETE", "/api/v1/copies/"+pub.ID, w.owner, nil, nil)
	if code, _ := w.page(t, pub.Link, ""); code != http.StatusNotFound {
		t.Fatalf("removed copy still served: %d", code)
	}
	w.home.mustCall(t, "GET", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, nil, &spec.SentCopyList{})
	if _, err := w.home.Library.ThreadView(context.Background(), w.ownerID, w.thread); err != nil {
		t.Fatalf("removing the copy touched the original: %v", err)
	}
}

func (w *world) send(t *testing.T, to string) spec.SentCopy {
	return w.sendOf(t, w.thread, to)
}

// sendOf sends one artifact; a person holds one copy of each, so a test that
// sends again posts another artifact first.
func (w *world) sendOf(t *testing.T, thread, to string) spec.SentCopy {
	w.host.Clock.Advance(time.Minute) // newest first, in the order sent
	var out spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+thread+"/send", w.owner, spec.SendInput{To: to, HostID: w.hostID}, &out)
	return out
}

func (w *world) shared(t *testing.T, token string) []spec.SharedItem {
	var out spec.SharedList
	w.host.mustCall(t, "GET", "/api/v1/shared", token, nil, &out)
	return out.Items
}

// The first share from someone new is a request with no title or content;
// Accept once opens it once, Always accept makes Ana a contact whose
// later shares arrive accepted, and the sender only ever sees "Sent".
// Requests never push.
func TestConsentRequestsAndAccepting(t *testing.T) {
	w := newWorld(t)
	sent := w.send(t, "@bao")
	if sent.State != spec.CopySent {
		t.Fatalf("the sender sees %q", sent.State)
	}
	items := w.shared(t, w.bao)
	if len(items) != 1 || items[0].State != spec.ShareRequest || items[0].Title != "" || items[0].From.Handle != "ana" ||
		items[0].From.Server == "" {
		t.Fatalf("a request shows who and what kind, nothing more: %+v", items)
	}
	req := items[0].ID
	if code, _ := w.host.call(t, "GET", "/api/v1/shared/"+req, w.bao, nil, nil); code != http.StatusForbidden {
		t.Fatalf("a request's content opened: %d", code)
	}
	var title spec.ShareTitle
	w.host.mustCall(t, "GET", "/api/v1/shared/"+req+"/title", w.bao, nil, &title)
	if title.Title != "Checkout redesign" {
		t.Fatalf("show title: %+v", title)
	}
	for _, kind := range []string{spec.EventShareRequested, spec.EventCopyShared} {
		if err := w.host.Notify.Handle(context.Background(), eventlogdomain.Event{Owner: w.baoID, Kind: kind, RefID: req}); err != nil {
			t.Fatal(err)
		}
	}
	if len(w.host.Push.Messages()) != 0 {
		t.Fatal("a share request pushed a notification")
	}

	var it spec.SharedItem
	w.host.mustCall(t, "POST", "/api/v1/shared/"+req+"/decide", w.bao, spec.ShareDecisionInput{Decision: spec.ShareAcceptOnce}, &it)
	var cp spec.SharedCopy
	w.host.mustCall(t, "GET", "/api/v1/shared/"+req, w.bao, nil, &cp)
	if cp.Content.Title != "Checkout redesign" || !strings.Contains(cp.Content.Post.SummaryHTML, "stays") || cp.Origin != (spec.CopyOrigin{Version: 1, At: cp.Origin.At}) {
		t.Fatalf("accepted copy: %+v", cp)
	}

}

// Always accept makes Ana a contact whose later shares arrive accepted;
// the sender only ever sees "Sent", and Bao's page for Ana and
// the filter by person show it.
func TestAlwaysAcceptAndTheSenderSeesSent(t *testing.T) {
	w := newWorld(t)
	w.send(t, "@bao")
	first := w.shared(t, w.bao)[0].ID
	w.host.mustCall(t, "POST", "/api/v1/shared/"+first+"/decide", w.bao, spec.ShareDecisionInput{Decision: spec.ShareAcceptOnce}, nil)
	threads := []string{w.thread, w.post(t, "Checkout redesign", ""), w.post(t, "Checkout redesign", "")}
	second := w.sendOf(t, threads[1], "@bao")
	items := w.shared(t, w.bao)
	if len(items) != 2 || items[0].State != spec.ShareRequest {
		t.Fatalf("accepting once doesn't accept the next: %+v", items)
	}
	w.host.mustCall(t, "POST", "/api/v1/shared/"+items[0].ID+"/decide", w.bao, spec.ShareDecisionInput{Decision: spec.ShareAcceptAlways}, nil)
	w.sendOf(t, threads[2], "@bao")
	items = w.shared(t, w.bao)
	if len(items) != 3 || items[0].State != spec.ShareAccepted || items[0].Title == "" {
		t.Fatalf("a contact's share arrives accepted: %+v", items)
	}
	for _, th := range threads {
		var mine spec.SentCopyList
		w.home.mustCall(t, "GET", "/api/v1/artifacts/"+th+"/copies", w.owner, nil, &mine)
		for _, c := range mine.Copies {
			if c.State != spec.CopySent {
				t.Fatalf("the sender learned more than Sent: %+v (second %s)", c, second.ID)
			}
		}
	}
	var page spec.PersonPage
	w.host.mustCall(t, "GET", "/api/v1/people/"+string(w.anaID), w.bao, nil, &page)
	if !page.Always || len(page.Received) != 3 {
		t.Fatalf("Ana's page for Bao: %+v", page)
	}
	var from spec.SharedList
	w.host.mustCall(t, "GET", "/api/v1/shared?from="+string(w.chiID), w.bao, nil, &from)
	if len(from.Items) != 0 {
		t.Fatalf("filter by person: %+v", from)
	}
}

// Decline removes a request; Block and report removes everything the
// sender sent and makes later sends fail quietly; Undo brings it back.
func TestDeclineBlockAndUndo(t *testing.T) {
	w := newWorld(t)
	w.send(t, "@chi")
	w.sendOf(t, w.post(t, "Checkout redesign", ""), "@chi")
	items := w.shared(t, w.chi)
	w.host.mustCall(t, "POST", "/api/v1/shared/"+items[1].ID+"/decide", w.chi, spec.ShareDecisionInput{Decision: spec.ShareDecline}, nil)
	if left := w.shared(t, w.chi); len(left) != 1 {
		t.Fatalf("decline removes it: %+v", left)
	}
	w.host.mustCall(t, "POST", "/api/v1/shared/"+items[1].ID+"/undo", w.chi, nil, nil)
	if back := w.shared(t, w.chi); len(back) != 2 {
		t.Fatalf("undo brings it back: %+v", back)
	}

	w.host.mustCall(t, "POST", "/api/v1/shared/"+items[0].ID+"/decide", w.chi, spec.ShareDecisionInput{Decision: spec.ShareBlock}, nil)
	if left := w.shared(t, w.chi); len(left) != 0 {
		t.Fatalf("blocking removes everything they sent: %+v", left)
	}
	quiet := w.sendOf(t, w.post(t, "Checkout redesign", ""), "@chi")
	if quiet.State != spec.CopySent || len(w.shared(t, w.chi)) != 0 {
		t.Fatalf("a blocked sender's send fails quietly: %+v", quiet)
	}
	var people spec.PeopleSettings
	w.host.mustCall(t, "GET", "/api/v1/people", w.chi, nil, &people)
	if len(people.Blocked) != 1 || people.Blocked[0].Handle != "ana" {
		t.Fatalf("blocked list: %+v", people)
	}
	w.host.mustCall(t, "POST", "/api/v1/shared/"+items[0].ID+"/undo", w.chi, nil, nil)
	if back := w.shared(t, w.chi); len(back) != 2 {
		t.Fatalf("undoing the block brings back what it hid: %+v", back)
	}
}

// Removing a copy from your library closes its page and takes it out of the
// library, and Undo brings both back.
func TestRemoveSharedOverHTTP(t *testing.T) {
	w := newWorld(t)
	w.send(t, "@chi")
	id := w.shared(t, w.chi)[0].ID
	var it spec.SharedItem
	w.host.mustCall(t, "POST", "/api/v1/shared/"+id+"/decide", w.chi, spec.ShareDecisionInput{Decision: spec.ShareAcceptOnce}, &it)
	check := func(when string, n, status int) {
		t.Helper()
		var lib spec.LibraryPage
		w.host.mustCall(t, "GET", "/api/v1/library", w.chi, nil, &lib)
		if len(lib.Items) != n || len(w.shared(t, w.chi)) != n {
			t.Fatalf("%s: library %+v, shared %+v, want %d", when, lib.Items, w.shared(t, w.chi), n)
		}
		if got, _ := w.page(t, it.Link, w.chi); got != status {
			t.Fatalf("%s: its page answers %d, want %d", when, got, status)
		}
	}
	check("accepted", 1, http.StatusOK)
	w.host.mustCall(t, "DELETE", "/api/v1/shared/"+id, w.chi, nil, nil)
	check("removed", 0, http.StatusNotFound)
	w.host.mustCall(t, "POST", "/api/v1/shared/"+id+"/undo", w.chi, nil, nil)
	check("after Undo", 1, http.StatusOK)

	var v spec.Version
	w.host.mustCall(t, "GET", "/api/v1/version", "", nil, &v)
	if !slices.Contains(v.Features, spec.FeatureRemoveReceived) {
		t.Fatalf("the version doesn't name it: %v", v.Features)
	}
}

// Taking a copy back closes it for the person, page included; who can
// send to you is yours to set.
func TestTakeBackAndWhoCanSend(t *testing.T) {
	w := newWorld(t)
	sent := w.send(t, "@bao")
	items := w.shared(t, w.bao)
	w.host.mustCall(t, "POST", "/api/v1/shared/"+items[0].ID+"/decide", w.bao, spec.ShareDecisionInput{Decision: spec.ShareAcceptOnce}, nil)
	items = w.shared(t, w.bao)
	if code, body := w.page(t, items[0].Link, w.bao); code != http.StatusOK || !strings.Contains(body, "Checkout redesign") {
		t.Fatalf("the person's page: %d %s", code, body)
	}
	if code, _ := w.page(t, items[0].Link, w.chi); code != http.StatusNotFound {
		t.Fatalf("someone else opened the person's page: %d", code)
	}
	if code, _ := w.page(t, items[0].Link, ""); code != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", code)
	}
	w.home.mustCall(t, "DELETE", "/api/v1/copies/"+sent.ID, w.owner, nil, nil)
	if left := w.shared(t, w.bao); len(left) != 0 {
		t.Fatalf("taken back: %+v", left)
	}
	if code, _ := w.page(t, items[0].Link, w.bao); code != http.StatusNotFound {
		t.Fatalf("a taken-back page: %d", code)
	}

	nobody := spec.SendersNobody
	w.host.mustCall(t, "POST", "/api/v1/people", w.bao, spec.PeopleInput{WhoCanSend: &nobody}, nil)
	if s := w.send(t, "@bao"); s.State != spec.CopySent || len(w.shared(t, w.bao)) != 0 {
		t.Fatalf("nobody can send: %+v", s)
	}
}

// agentPublishes lists the hosts as the agent and publishes there at once, which tells the owner (copy.published).
func (w *world) agentPublishes(t *testing.T) {
	t.Helper()
	var hosts spec.AgentHostList
	w.home.mustCall(t, "GET", "/api/v1/hosts", w.agent, nil, &hosts)
	if len(hosts.Hosts) != 1 || hosts.Hosts[0].Name != "Mutex" || !hosts.Hosts[0].AgentsMayPublish {
		t.Fatalf("hosts: %+v", hosts)
	}
	sub := w.home.Bus.Subscribe(16)
	defer sub.Close()
	var out spec.AgentShareOutput
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/share", w.agent, spec.AgentShareInput{To: "mutex"}, &out)
	if out.Status != spec.SharePublished || !strings.Contains(out.Link, "/p/") {
		t.Fatalf("published: %+v", out)
	}
	if e := <-sub.C; e.Kind != eventlogdomain.EventCopyPublished || e.ThreadID != w.thread {
		t.Fatalf("publishing tells the owner, naming the artifact: %+v", e)
	}
}

// Agents publish at once where agents may publish; sending to a person
// always waits for the owner's OK.
func TestAgentsPublishAndAskToSend(t *testing.T) {
	w := newWorld(t)
	w.agentPublishes(t)
	w.post(t, "Checkout redesign", w.thread) // The link shows the version before, so sharing this one asks.
	var out spec.AgentShareOutput
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/share", w.agent, spec.AgentShareInput{ToPerson: "@bao", Host: "Mutex"}, &out)
	if out.Status != spec.ShareWaiting || out.RequestID == "" || len(w.shared(t, w.bao)) != 0 {
		t.Fatalf("a send to a person waits: %+v", out)
	}
	off := false
	w.home.mustCall(t, "POST", "/api/v1/share-hosts/"+w.hostID, w.owner, spec.ShareHostSettings{AgentsMayPublish: &off}, nil)
	var waiting spec.AgentShareOutput
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/share", w.agent, spec.AgentShareInput{To: "Mutex", Reason: "the finance team asked"}, &waiting)
	if waiting.Status != spec.ShareWaiting {
		t.Fatalf("with agents' publishing off it asks: %+v", waiting)
	}
	// Asking again is the same request, and the agent reads where it stands.
	var again spec.AgentShareOutput
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/share", w.agent, spec.AgentShareInput{To: "Mutex"}, &again)
	if again.RequestID != waiting.RequestID {
		t.Fatalf("again %+v, want request %s", again, waiting.RequestID)
	}
	w.agentReads(t, waiting.RequestID, spec.ShareWaiting)
	var reqs spec.PublishRequestList
	w.home.mustCall(t, "GET", "/api/v1/publish-requests", w.owner, nil, &reqs)
	if len(reqs.Requests) != 2 || reqs.Requests[0].Title == "" {
		t.Fatalf("requests: %+v", reqs)
	}
	wantReasons(t, reqs.Requests, map[string]string{waiting.RequestID: "the finance team asked"})
	var allowed spec.AgentShareOutput
	w.home.mustCall(t, "POST", "/api/v1/publish-requests/"+out.RequestID+"/decide", w.owner, spec.PublishDecisionInput{Decision: spec.PublishAllow}, &allowed)
	items := w.shared(t, w.bao)
	if allowed.Status != spec.CopySent || len(items) != 1 {
		t.Fatalf("allowed send: %+v %+v", allowed, items)
	}
	w.home.mustCall(t, "POST", "/api/v1/publish-requests/"+waiting.RequestID+"/decide", w.owner, spec.PublishDecisionInput{Decision: spec.PublishDeny}, nil)
	if code, _ := w.home.call(t, "POST", "/api/v1/publish-requests/"+waiting.RequestID+"/decide", w.owner,
		spec.PublishDecisionInput{Decision: spec.PublishAllow}, nil); code != http.StatusConflict {
		t.Fatalf("answered twice: %d", code)
	}
	w.undoTakesBackOnlyANo(t, out.RequestID, waiting.RequestID)
	// The agent learns both answers, and a no is not asked again.
	w.agentReads(t, out.RequestID, spec.CopySent)
	w.home.Clock.Advance(sharingdomain.UndoWindow)
	w.agentReads(t, waiting.RequestID, spec.ShareDenied)
	if code, _ := w.home.call(t, "POST", "/api/v1/artifacts/"+w.thread+"/share", w.agent, spec.AgentShareInput{To: "Mutex"}, nil); code != http.StatusForbidden {
		t.Fatalf("asking again after a no: %d", code)
	}
}

// wantReasons checks each request's reason; one missing from want has none,
// as every request from an older CLI.
func wantReasons(t *testing.T, reqs []spec.PublishRequest, want map[string]string) {
	t.Helper()
	for _, r := range reqs {
		if r.Reason != want[r.ID] {
			t.Fatalf("request %s shows the reason %q, want %q", r.ID, r.Reason, want[r.ID])
		}
	}
}

// undoTakesBackOnlyANo undoes both answers: the allowed request refuses, the
// denied one waits again. It leaves that one denied.
func (w *world) undoTakesBackOnlyANo(t *testing.T, allowed, denied string) {
	t.Helper()
	const base = "/api/v1/publish-requests/"
	if code, _ := w.home.call(t, "POST", base+allowed+"/undo", w.owner, nil, nil); code != http.StatusConflict {
		t.Fatalf("undo an allow: %d", code)
	}
	w.home.mustCall(t, "POST", base+denied+"/undo", w.owner, nil, nil)
	w.agentReads(t, denied, spec.ShareWaiting)
	w.home.mustCall(t, "POST", base+denied+"/decide", w.owner, spec.PublishDecisionInput{Decision: spec.PublishDeny}, nil)
}

// agentReads checks what the agent is told about its request id.
func (w *world) agentReads(t *testing.T, id, status string) {
	t.Helper()
	var state spec.AgentShareOutput
	w.home.mustCall(t, "GET", "/api/v1/publish-requests/"+id+"/wait?timeout=0", w.agent, nil, &state)
	if state.Status != status || state.RequestID != id {
		t.Fatalf("request %s reads %+v, want %s", id, state, status)
	}
}

// A server that publishes here can be renamed; its key keeps working.
func TestRenamingAServerThatPublishesHere(t *testing.T) {
	w := newWorld(t)
	var keys spec.HostKeyList
	w.host.mustCall(t, "GET", "/api/v1/host-keys", w.ana, nil, &keys)
	if len(keys.Keys) != 1 || keys.Keys[0].Label != "Home" {
		t.Fatalf("keys before: %+v", keys.Keys)
	}
	path := "/api/v1/host-keys/" + keys.Keys[0].ID
	var renamed spec.HostKey
	w.host.mustCall(t, "POST", path, w.ana, spec.HostKeyInput{Label: "  Office server "}, &renamed)
	if renamed.ID != keys.Keys[0].ID || renamed.Label != "Office server" {
		t.Fatalf("renamed: %+v", renamed)
	}
	w.host.mustCall(t, "GET", "/api/v1/host-keys", w.ana, nil, &keys)
	if len(keys.Keys) != 1 || keys.Keys[0].Label != "Office server" {
		t.Fatalf("keys after: %+v", keys.Keys)
	}
	if code, _ := w.host.call(t, "POST", path, w.bao, spec.HostKeyInput{Label: "Mine"}, nil); code != http.StatusNotFound {
		t.Fatalf("another account renamed the key: %d", code)
	}
	if code, _ := w.host.call(t, "POST", path, w.ana, spec.HostKeyInput{Label: strings.Repeat("x", 81)}, nil); code != http.StatusBadRequest {
		t.Fatalf("a name that is too long: %d", code)
	}
	// The renamed key still publishes.
	var pub spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copies", w.owner, spec.PublishInput{HostID: w.hostID}, &pub)
	if pub.Link == "" {
		t.Fatalf("publish after the rename: %+v", pub)
	}
}
