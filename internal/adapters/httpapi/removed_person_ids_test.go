package httpapi_test

import (
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/adapters/publicpage"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// headerTap keeps the headers of the last answer of one server.
type headerTap struct {
	next http.RoundTripper
	host string
	mu   sync.Mutex
	last http.Header
}

func (x *headerTap) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := x.next.RoundTrip(r)
	if err == nil && r.URL.Host == x.host {
		x.mu.Lock()
		x.last = res.Header.Clone()
		x.mu.Unlock()
	}
	return res, err
}

// headers are the headers of the last answer, without what no two answers
// share: the time, the request's number and the length, which the body gives.
func (x *headerTap) headers() string {
	x.mu.Lock()
	defer x.mu.Unlock()
	var out []string
	for _, k := range slices.Sorted(maps.Keys(x.last)) {
		switch k {
		case "Date", "X-Request-Id", "Content-Length":
			continue
		}
		out = append(out, k+": "+strings.Join(x.last[k], ","))
	}
	return strings.Join(out, "\n")
}

// tapped records the headers of h's answers until the test ends.
func tapped(t *testing.T, h *harness) *headerTap {
	t.Helper()
	client := h.srv.Client()
	old := client.Transport
	tap := &headerTap{next: old, host: strings.TrimPrefix(h.srv.URL, "http://")}
	client.Transport = tap
	t.Cleanup(func() { client.Transport = old })
	return tap
}

// outside is Chi's world with Eve really let in and really removed, and Sam,
// who never was in.
type outside struct {
	*harness
	chi, eve                                kernel.OwnerID
	chiToken, eveToken, eveKey, samToken    string
	chis, eves                              map[string]string
	linkAddress, deletedAddress, offAddress string
	chiActor                                library.Actor
	sams                                    map[string]string
	// seen is the last event Eve had when she was removed.
	seen int64
}

// tokenOf is the last part of a link's address.
func tokenOf(address string) string { return address[strings.LastIndex(address, "/")+1:] }

// freeAddress is an address of the same shape that no link has.
func freeAddress(address string) string {
	token := tokenOf(address)
	return strings.TrimSuffix(address, token) + strings.Map(func(r rune) rune {
		if r == 'q' {
			return 'r'
		}
		return 'q'
	}, token)
}

func newOutside(t *testing.T) *outside { return newWorldOf(t, true) }

// newWorldOf is newOutside, with Eve still in when removed is false.
func newWorldOf(t *testing.T, removed bool) *outside {
	t.Helper()
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	w := &outside{harness: h}
	no := false
	h.Public(t)
	h.Person(t, "bao")
	w.chi, w.chiToken = h.Person(t, "chi")
	w.eve, w.eveToken = h.Person(t, "eve")
	var sam kernel.OwnerID
	sam, w.samToken = h.Person(t, "sam")
	_, samActor := h.Session(t, h.machineOf(t, sam, "sam-box"), "s-4")
	name := "Zzchiname"
	if _, err := h.Sharing.SetPeople(t.Context(), w.chi, sharing.PeopleInput{Name: &name}); err != nil {
		t.Fatal(err)
	}
	_, chiActor := h.Session(t, h.machineOf(t, w.chi, "chi-box"), "s-2")
	w.chiActor = chiActor
	var eveActor library.Actor
	w.eveKey, eveActor = h.Session(t, h.machineOf(t, w.eve, "eve-box"), "s-3")
	w.chis = h.things(t, w.chi, w.chiToken, chiActor, "Chicory")
	w.eves = h.things(t, w.eve, w.eveToken, eveActor, "Evergreen")
	w.sams = h.things(t, sam, w.samToken, samActor, "Samphire")
	if err := h.Store.Permission().SetLevel(t.Context(), w.eve, permissiondomain.LevelEverything, h.Clock.Now()); err != nil {
		t.Fatal(err)
	}
	// The real way in: Chi gives, Eve accepts, reads, marks and writes.
	for _, kind := range []string{"note", "page"} {
		id := w.chis[kind]
		h.mustCall(t, "POST", "/api/v1/artifacts/"+id+"/people", w.chiToken, spec.ShareGiveInput{To: "@eve", Role: spec.RoleEdit}, nil)
		h.mustCall(t, "POST", "/api/v1/shared/"+id+"/decide", w.eveToken, spec.ShareDecisionInput{Decision: spec.ShareAcceptOnce}, nil)
		h.mustCall(t, "GET", "/api/v1/threads/"+id, w.eveToken, nil, nil)
		h.mustCall(t, "POST", "/api/v1/artifacts/"+id+"/star", w.eveToken, nil, nil)
		h.mustCall(t, "POST", "/api/v1/threads/"+id+"/read", w.eveToken, nil, nil)
	}
	h.mustCall(t, "POST", "/api/v1/replies", w.eveToken, spec.ReplyInput{PostID: w.chis["post"], Kind: spec.ReplyNote, Text: "Evergreen was here"}, nil)
	var link, off, gone spec.ShareLink
	links := "/api/v1/artifacts/" + w.chis["note"] + "/links"
	h.mustCall(t, "POST", links, w.chiToken, spec.ShareLinkInput{Name: "open", Role: spec.RoleView, SendID: "press-open"}, &link)
	h.mustCall(t, "POST", links, w.chiToken, spec.ShareLinkInput{Name: "off", Role: spec.RoleView, SendID: "press-off"}, &off)
	h.mustCall(t, "POST", links, w.chiToken, spec.ShareLinkInput{Name: "gone", Role: spec.RoleView, SendID: "press-gone"}, &gone)
	h.mustCall(t, "DELETE", "/api/v1/share-links/"+gone.ID, w.chiToken, nil, nil)
	w.linkAddress, w.offAddress, w.deletedAddress = link.Address, off.Address, gone.Address
	h.mustCall(t, "POST", "/api/v1/share-links/"+off.ID, w.chiToken, spec.ShareLinkSetInput{On: &no}, nil)
	// The check of the lists means something only if they named it while she was in.
	if in := h.answer(t, "GET", "/api/v1/shared?what=original", w.eveToken); !strings.Contains(in, "Chicory") {
		t.Fatalf("Shared with you never named Chi's artifact: %s", in)
	}
	if in := h.answer(t, "GET", "/api/v1/library?originals=true&archived=true", w.eveToken); !strings.Contains(in, "Chicory") {
		t.Fatalf("Eve's lists never named Chi's artifact: %s", in)
	}
	if !removed {
		return w
	}
	// The real way out.
	for _, kind := range []string{"note", "page"} {
		h.mustCall(t, "POST", "/api/v1/artifacts/"+w.chis[kind]+"/people/"+string(w.eve), w.chiToken, spec.SharePersonInput{Removed: true}, nil)
	}
	var seen spec.EventList
	h.mustCall(t, "GET", "/api/v1/events?after=1", w.eveToken, nil, &seen)
	w.seen = seen.Last
	// What Eve never saw.
	if err := h.Library.Rename(t.Context(), w.chi, w.chis["note"], "Quokka plan"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Library.AddReply(t.Context(), w.chi, library.ReplyInput{PostID: w.chis["post"], Kind: spec.ReplyNote, Text: "Quokka reply"}); err != nil {
		t.Fatal(err)
	}
	return w
}

// A removed person's former ids answer every call as made-up ones do: status,
// body and headers. So do a stranger's. The table is logged with -v.
func TestARemovedPersonsIDsAnswerAsMadeUpOnesWithHeaders(t *testing.T) {
	parallelFields(t, removedGroup)
}

func removedGroup(t *testing.T, group int) {
	w := newOutside(t)
	tap := tapped(t, w.harness)
	type row struct{ same, differ int }
	table := map[string]*row{}
	try := func(who, token string, auths []spec.Auth, own map[string]string) {
		place := 0
		for _, e := range spec.Endpoints {
			if !slices.Contains(auths, e.Auth) {
				continue
			}
			for _, p := range slotsOf(e, own) {
				if noIDs[p.at] != "" {
					continue
				}
				place++
				if (place-1)%probeGroups != group {
					continue
				}
				r := table[who+" | "+e.Name]
				if r == nil {
					r = &row{}
					table[who+" | "+e.Name] = r
				}
				nones := map[string][2]string{}
				for _, kind := range slices.Sorted(maps.Keys(w.chis)) {
					id := w.chis[kind]
					if strings.HasPrefix(id, "o_") {
						continue
					}
					prefix, _, _ := strings.Cut(id, "_")
					if len(id) == 64 {
						prefix = "a hash"
					}
					if _, asked := nones[prefix]; !asked {
						p.unhurried(w.harness, t, token, madeUp(id))
						body := p.unhurried(w.harness, t, token, madeUp(id))
						nones[prefix] = [2]string{body, tap.headers()}
					}
					theirs := p.unhurried(w.harness, t, token, id)
					head := tap.headers()
					if plain(theirs) != plain(nones[prefix][0]) || head != nones[prefix][1] {
						r.differ++
						t.Errorf("%s: %s with Chi's %s\n theirs:  %.300s\n made up: %.300s\n headers theirs:\n%s\n headers made up:\n%s", who, p.at, kind,
							theirs, nones[prefix][0], head, nones[prefix][1])
						continue
					}
					r.same++
				}
			}
		}
	}
	try("eve, removed", w.eveToken, []spec.Auth{spec.AuthOwner, spec.AuthAny}, w.eves)
	try("eve's agent", w.eveKey, []spec.Auth{spec.AuthSession, spec.AuthAny}, w.eves)
	try("sam, a stranger", w.samToken, []spec.Auth{spec.AuthOwner, spec.AuthAny}, w.sams)
	names := slices.Collect(maps.Keys(table))
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "%s | same %d | differ %d\n", n, table[n].same, table[n].differ)
	}
	t.Logf("who | call | answers the same as a made-up id | differ\n%s", b.String())
}

// The addresses of Chi's links answer a removed person as a made-up address
// does, over the API: status, body and headers.
func TestALinksAddressToARemovedPerson(t *testing.T) {
	w := newOutside(t)
	tap := tapped(t, w.harness)
	for _, call := range []string{"/api/v1/share-links/look", "/api/v1/share-links/accept"} {
		ask := func(token, address string) string {
			got := w.answerTo(t, "POST", call, token, `{"token":"`+address+`"}`)
			return plain(got) + "\n" + tap.headers()
		}
		for who, token := range map[string]string{"eve, removed": w.eveToken} {
			none := ask(token, freeAddress(w.linkAddress))
			for name, address := range map[string]string{"open": w.linkAddress, "off": w.offAddress, "deleted": w.deletedAddress} {
				got := ask(token, address)
				t.Logf("%s | %s | %s link | %.120s", call, who, name, strings.ReplaceAll(got, "\n", " "))
				if got != none {
					t.Errorf("%s by %s with the address of Chi's %s link:\n%s\na made-up one:\n%s", call, who, name, got, none)
				}
			}
		}
		// Sam never was in: a deleted link is as one that never was.
		none := ask(w.samToken, freeAddress(w.linkAddress))
		if got := ask(w.samToken, w.deletedAddress); got != none {
			t.Errorf("%s by a stranger with the address of a deleted link:\n%s\na made-up one:\n%s", call, got, none)
		}
	}
}

// Nothing a removed person can list says what the artifact became after they
// were removed, nor the owner's email.
func TestARemovedPersonsListsSayNothingNew(t *testing.T) {
	t.Parallel()
	w := newOutside(t)
	lists := w.listsAfterRemoval(t)
	// Eve starred both of Chi's artifacts; her own two have no star.
	if got := lists["eve library?originals=true&archived=true"]; !strings.Contains(got, `"counts":{"total":2,"matching":2,"needs_you":1,"starred":0,`) {
		t.Errorf("Eve's counts after she was removed: %s", got)
	}
	for _, name := range slices.Sorted(maps.Keys(lists)) {
		got := lists[name]
		if strings.HasPrefix(name, "eve events") && !strings.Contains(name, "after=") {
			continue // what she was told while she was in
		}
		for _, word := range []string{"Quokka", "chi@example.com", w.chis["note"], w.chis["page"]} {
			if strings.Contains(got, word) {
				at := strings.Index(got, word)
				t.Errorf("%s holds %q: …%s…", name, word, got[max(0, at-200):min(len(got), at+200)])
			}
		}
		for _, word := range []string{"Chicory", "Zzchiname"} {
			if strings.Contains(got, word) {
				at := strings.Index(got, word)
				t.Logf("still there, from before the removal: %s holds %q: …%s…", name, word, got[max(0, at-150):min(len(got), at+150)])
			}
		}
	}
}

func (w *outside) listsAfterRemoval(t *testing.T) map[string]string {
	t.Helper()
	lists := map[string]string{}
	for _, e := range spec.Endpoints {
		if e.Method != http.MethodGet || strings.Contains(e.Path, "{") || strings.HasSuffix(e.Path, "/stream") || e.Name == "account-export" {
			continue
		}
		switch e.Auth {
		case spec.AuthOwner, spec.AuthAny:
			lists["eve "+e.Name] = w.answer(t, e.Method, e.Path, w.eveToken)
			for _, q := range []string{"?q=Quokka&originals=true", "?q=Chicory&originals=true", "?what=original", "?what=original,copy,page&pages=true",
				"?originals=true&archived=true", fmt.Sprintf("?after=%d", w.seen)} {
				lists["eve "+e.Name+q] = w.answer(t, e.Method, e.Path+q, w.eveToken)
			}
		case spec.AuthSession:
			lists["eve's agent "+e.Name] = w.answer(t, e.Method, e.Path, w.eveKey)
			lists["eve's agent "+e.Name+"?shared=1"] = w.answer(t, e.Method, e.Path+"?originals=true", w.eveKey)
		default:
		}
	}
	return lists
}

// The page at a link's address: no title, whoever looks, and to a removed
// person the same page as at a made-up address.
func TestTheDoorToARemovedPerson(t *testing.T) {
	w := newOutside(t)
	pages := publicpage.New(publicpage.Deps{Sharing: w.Sharing, Access: w.Access, Accounts: w.Accounts, Signin: w.Signin,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Cookie: httpapi.CookieName, AppURL: "https://app.cadenza.test/", PublicURL: w.BaseURL})
	open := func(token, address string) string {
		r := httptest.NewRequest("GET", "https://cadenza.test/l/"+address, nil)
		if token != "" {
			r.AddCookie(&http.Cookie{Name: httpapi.CookieName, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		}
		rec := httptest.NewRecorder()
		pages.ServeHTTP(rec, r)
		var head []string
		for _, k := range slices.Sorted(maps.Keys(rec.Header())) {
			if k != "Set-Cookie" {
				head = append(head, k+": "+strings.Join(rec.Header()[k], ","))
			}
		}
		return rec.Result().Status + "\n" + strings.Join(head, "\n") + "\n" + rec.Body.String()
	}
	free := freeAddress(w.linkAddress)
	for who, token := range map[string]string{"nobody": "", "sam": w.samToken, "eve, removed": w.eveToken} {
		none := open(token, tokenOf(free))
		for name, address := range map[string]string{"open": w.linkAddress, "off": w.offAddress, "deleted": w.deletedAddress} {
			address, free := tokenOf(address), tokenOf(free)
			got := open(token, address)
			status, _, _ := strings.Cut(got, "\n")
			t.Logf("door | %s | %s link | %s | same as made-up: %v", who, name, status, strings.ReplaceAll(got, address, "T") == strings.ReplaceAll(none, free, "T"))
			for _, word := range []string{"Quokka", "Chicory", "chi@example.com", w.chis["note"]} {
				if strings.Contains(got, word) {
					t.Errorf("the door of the %s link shows %s %q", name, who, word)
				}
			}
			if (who == "eve, removed" || name == "deleted") && strings.ReplaceAll(got, address, "T") != strings.ReplaceAll(none, free, "T") {
				t.Errorf("the door of the %s link to %s:\n%.600s\nat a made-up address:\n%.600s", name, who, got, none)
			}
		}
	}
}

// The calls that take a person's id, with one nobody has, one of somebody who
// never was in, and one of somebody removed: to anybody but the owner all
// three answer the same. What the owner is told is logged.
func TestAPersonsIDInAPath(t *testing.T) {
	t.Parallel()
	w := newOutside(t)
	tap := tapped(t, w.harness)
	sam := w.accountOf(t, w.samToken)
	dan, danToken := w.Person(t, "dan")
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.chis["note"]+"/people", w.chiToken, spec.ShareGiveInput{To: "@dan", Role: spec.RoleEdit}, nil)
	w.mustCall(t, "POST", "/api/v1/shared/"+w.chis["note"]+"/decide", danToken, spec.ShareDecisionInput{Decision: spec.ShareAcceptOnce}, nil)
	people := map[string]string{"nobody's": kernel.NewID("o"), "sam's, never in": string(sam), "eve's, removed": string(w.eve), "dan's, in": string(dan)}
	calls := map[string][3]string{
		"share-person-set role":    {"POST", "/api/v1/artifacts/" + w.chis["note"] + "/people/", `{"role":"view"}`},
		"share-person-set removed": {"POST", "/api/v1/artifacts/" + w.chis["note"] + "/people/", `{"removed":true}`},
		"copy-reader-remove":       {"DELETE", "/api/v1/copies/" + w.chis["copy"] + "/readers/", `{}`},
		"person":                   {"GET", "/api/v1/people/", ``},
	}
	for _, name := range slices.Sorted(maps.Keys(calls)) {
		c := calls[name]
		for _, who := range []struct{ name, token string }{{"eve, removed", w.eveToken}, {"sam, a stranger", w.samToken}, {"dan, who may edit", danToken}, {"chi, the owner", w.chiToken}} {
			if who.name == "chi, the owner" && name == "share-person-set removed" {
				continue // it would take Dan out for the calls after it
			}
			answers := map[string]string{}
			for _, whose := range slices.Sorted(maps.Keys(people)) {
				got := w.answerTo(t, c[0], c[1]+people[whose], who.token, c[2])
				answers[whose] = strings.ReplaceAll(plain(got), people[whose], "ID") + "\n" + tap.headers()
				t.Logf("%s | by %s | %s id | %.160s", name, who.name, whose, got)
				if strings.Contains(got, "@example.com") {
					t.Errorf("%s by %s with %s id shows an email: %s", name, who.name, whose, got)
				}
			}
			if name == "person" || who.name == "chi, the owner" {
				continue // a profile is for whoever has its id; the owner knows who is in
			}
			for whose, got := range answers {
				if got != answers["nobody's"] {
					t.Errorf("%s by %s with %s id:\n%s\nwith nobody's:\n%s", name, who.name, whose, got, answers["nobody's"])
				}
			}
		}
	}
}

// crossing is Chi's world with Eve in two of Chi's artifacts, and private
// things of Chi's beside them.
type crossing struct {
	*outside
	tap                                    *headerTap
	privatePage, privatePost, privateNote  string
	privateQuestion, privateFile, noteFile string
	otherSession                           string
	size, asked                            int
	state                                  func() string
}

func newCrossing(t *testing.T) *crossing {
	t.Helper()
	w := &crossing{outside: newWorldOf(t, false)}
	w.tap = tapped(t, w.harness)
	ctx := t.Context()
	data := []byte("private pixels")
	ref := w.UploadAs(t, w.chiActor, "private.png", media.TypePNG, data)
	shown, err := w.Library.Show(ctx, w.chiActor, library.ShowInput{Title: "Private plan", Summary: "private", RetryID: "private-1",
		Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	asked, err := w.Library.Ask(ctx, w.chiActor, library.AskInput{Text: "Private question?", PostID: shown.PostID, RetryID: "private-q"})
	if err != nil {
		t.Fatal(err)
	}
	_, other := w.Session(t, w.machineOf(t, w.chi, "chi-laptop"), "s-other")
	w.privatePage, w.privatePost, w.privateQuestion, w.privateFile, w.size = shown.ThreadID, shown.PostID, asked.QuestionID, ref.SHA256, len(data)
	w.privateNote, w.noteFile = w.sharedNote(t, w.chiToken, "Private note")
	w.otherSession = other.SessionID
	w.state = func() string {
		var b strings.Builder
		for _, p := range []string{"/api/v1/threads/" + w.privatePage, "/api/v1/threads/" + w.privateNote, "/api/v1/artifacts/" + w.privatePage + "/access",
			"/api/v1/artifacts/" + w.privateNote + "/access", "/api/v1/grants"} {
			b.WriteString(w.answer(t, "GET", p, w.chiToken) + "\n")
		}
		return asOf.ReplaceAllString(b.String(), "")
	}
	return w
}

// question is a new question in the shared page, for a call that answers one.
func (w *crossing) question(t *testing.T) string {
	t.Helper()
	w.asked++
	q, err := w.Library.Ask(t.Context(), w.chiActor, library.AskInput{Text: "Shared question?", PostID: w.chis["post"], RetryID: fmt.Sprint("shared-q-", w.asked)})
	if err != nil {
		t.Fatal(err)
	}
	return q.QuestionID
}

// cross is one call of Eve's about a shared artifact with ID for an id of
// something else, and Q for a question of the shared page nobody answered.
type cross struct{ name, method, path, body, private, kind string }

// same asks c with Chi's private thing and with a made-up id of its kind, and
// reports whether status, body and headers are the same.
func (w *crossing) same(t *testing.T, c cross) bool {
	t.Helper()
	ask := func(id string) string {
		fill := strings.NewReplacer("ID", id, "Q", w.question(t), "SEND", fmt.Sprintf("send-%06d", w.asked))
		got := w.answerTo(t, c.method, fill.Replace(c.path), w.eveToken, fill.Replace(c.body))
		return strings.ReplaceAll(plain(got), id, "ID") + "\n" + w.tap.headers()
	}
	free := sha(kernel.NewID("x"))
	if c.kind != "" {
		free = kernel.NewID(c.kind)
	}
	got, none := ask(c.private), ask(free)
	first := func(s string) string { line, _, _ := strings.Cut(s, "\n"); return line }
	t.Logf("%s | Chi's private one: %.150s | made up: %.150s", c.name, first(got), first(none))
	if got != none {
		t.Errorf("%s with Chi's private one:\n%s\nwith a made-up one:\n%s", c.name, got, none)
	}
	return got == none
}

func (w *crossing) file(hash string) string {
	return fmt.Sprintf(`{"sha256":%q,"size":%d,"type":"image/png","name":"private.png"}`, hash, w.size)
}

// Somebody who may edit one artifact of Chi's reaches nothing else of Chi's
// through it: an id of Chi's other, private things in a call about the shared
// one answers as a made-up id does, and the private things stay as they were.
func TestASharedArtifactIsNoWayToTheOwnersOthers(t *testing.T) {
	t.Parallel()
	w := newCrossing(t)
	page, note, post := w.chis["page"], w.chis["note"], w.chis["post"]
	before := w.state()
	for _, c := range []cross{
		{"answer.artifacts", "POST", "/api/v1/questions/Q/answer", `{"text":"yes","artifacts":["ID"]}`, w.privatePage, "t"},
		{"answer.artifacts, a note", "POST", "/api/v1/questions/Q/answer", `{"text":"yes","artifacts":["ID"]}`, w.privateNote, "t"},
		{"answer.post_id", "POST", "/api/v1/questions/Q/answer", `{"text":"yes","post_id":"ID"}`, w.privatePost, "p"},
		{"answer.files", "POST", "/api/v1/questions/Q/answer", `{"text":"yes","files":[` + w.file("ID") + `]}`, w.privateFile, ""},
		{"send-answers.answers.session_id", "POST", "/api/v1/threads/" + page + "/answers",
			`{"send_id":"SEND","answers":[{"question_id":"Q","text":"yes","session_id":"ID"}]}`, w.otherSession, "s"},
		{"send-answers.answers.files", "POST", "/api/v1/threads/" + page + "/answers",
			`{"send_id":"SEND","answers":[{"question_id":"Q","text":"yes","files":[` + w.file("ID") + `]}]}`, w.privateFile, ""},
		{"add-reply.artifacts", "POST", "/api/v1/replies", `{"post_id":"` + post + `","kind":"note","text":"see","artifacts":["ID"]}`, w.privatePage, "t"},
		{"add-reply.session_id", "POST", "/api/v1/replies", `{"post_id":"` + post + `","kind":"note","text":"see","session_id":"ID"}`, w.otherSession, "s"},
		{"add-reply.files", "POST", "/api/v1/replies", `{"post_id":"` + post + `","kind":"note","text":"see","files":[` + w.file("ID") + `]}`, w.privateFile, ""},
		{"note-save.files", "POST", "/api/v1/artifacts/" + note + "/note", `{"base_version":1,"body":"mine now","files":[` + w.file("ID") + `]}`, w.privateFile, ""},
		{"note-save.files, of a private note", "POST", "/api/v1/artifacts/" + note + "/note", `{"base_version":1,"body":"mine now","files":[` + w.file("ID") + `]}`, w.noteFile, ""},
		{"member-file.sha256", "GET", "/api/v1/artifacts/" + page + "/files/ID", ``, w.privateFile, ""},
		{"member-file.sha256, of a private note", "GET", "/api/v1/artifacts/" + note + "/files/ID", ``, w.noteFile, ""},
	} {
		w.same(t, c)
	}
	if after := w.state(); after != before {
		t.Errorf("Chi's private things changed:\n%s\nwere\n%s", after, before)
	}
	for _, id := range []string{page, note} {
		if got := w.answer(t, "GET", "/api/v1/threads/"+id, w.eveToken); strings.Contains(got, "Private") || strings.Contains(got, w.privatePage) || strings.Contains(got, w.privateNote) {
			t.Errorf("Eve reads of Chi's private things in the shared one: %s", got)
		}
	}
}

// Sending answers in a shared artifact tells nothing of the owner's other
// artifacts: a question or a version of a private one is as one nobody has.
func TestSendingAnswersTellsNothingOfTheOwnersOtherArtifacts(t *testing.T) {
	w := newCrossing(t)
	answers := "/api/v1/threads/" + w.chis["page"] + "/answers"
	before := w.state()
	for _, c := range []cross{
		{"send-answers.answers.question_id", "POST", answers, `{"send_id":"SEND","answers":[{"question_id":"ID","text":"yes"}]}`, w.privateQuestion, "q"},
		{"send-answers.comments.post_id", "POST", answers, `{"send_id":"SEND","comments":[{"post_id":"ID","kind":"note","text":"hello"}]}`, w.privatePost, "p"},
	} {
		w.same(t, c)
	}
	if after := w.state(); after != before {
		t.Errorf("Chi's private things changed:\n%s\nwere\n%s", after, before)
	}
}

// Somebody taken out of a copy by link meets a made-up address where the
// link was: over the API and at its page. The copy's id is theirs no more.
func TestACopyLinkToAReaderWhoWasTakenOut(t *testing.T) {
	w := newWorld(t)
	var c spec.SentCopy
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/copy-links", w.owner, spec.CopyLinkInput{HostID: w.hostID, SendID: "press-0001", Name: "Team"}, &c)
	slug := tokenOf(c.Link)
	var bao spec.SharedItem
	w.host.mustCall(t, "POST", "/api/v1/copy-links/accept", w.bao, spec.CopyLinkAcceptInput{Slug: slug}, &bao)
	w.host.mustCall(t, "POST", "/api/v1/copy-links/accept", w.chi, spec.CopyLinkAcceptInput{Slug: slug}, nil)
	readers := "/api/v1/copies/" + c.ID + "/readers/"
	for whose, id := range map[string]string{"nobody's": kernel.NewID("o"), "ana's, who never accepted": string(w.anaID)} {
		t.Logf("copy-reader-remove | by the owner | %s id | %.200s", whose, w.home.answer(t, "DELETE", readers+id, w.owner))
	}
	w.home.mustCall(t, "DELETE", readers+string(w.baoID), w.owner, nil, nil)
	t.Logf("copy-reader-remove | by the owner | bao's, taken out before | %.200s", w.home.answer(t, "DELETE", readers+string(w.baoID), w.owner))

	free := strings.Map(func(r rune) rune {
		if r == 'q' {
			return 'r'
		}
		return 'q'
	}, slug)
	for name, ask := range map[string]func(token, slug string) string{
		"copy-link-accept": func(token, slug string) string {
			return w.host.answerTo(t, "POST", "/api/v1/copy-links/accept", token, `{"slug":"`+slug+`"}`)
		},
		"the page /s/": func(token, slug string) string {
			req, err := http.NewRequestWithContext(t.Context(), "GET", w.host.srv.URL+"/s/"+slug, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.AddCookie(&http.Cookie{Name: httpapi.CookieName, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			return res.Status + " " + string(b)
		},
	} {
		got, none := ask(w.bao, slug), ask(w.bao, free)
		t.Logf("%s | bao, taken out | the link: %.90s | made up: %.90s", name, got, none)
		if strings.ReplaceAll(plain(got), slug, "S") != strings.ReplaceAll(plain(none), free, "S") {
			t.Errorf("%s by Bao, taken out, with the link's address:\n%.700s\nwith a made-up one:\n%.700s", name, got, none)
		}
		if strings.Contains(got, "Checkout") || strings.Contains(got, "@example.com") {
			t.Errorf("%s tells Bao, taken out, a title or an address: %.700s", name, got)
		}
	}
	madeUp := kernel.NewID("sc")
	if got, none := w.host.answer(t, "GET", "/api/v1/shared/"+bao.ID, w.bao), w.host.answer(t, "GET", "/api/v1/shared/"+madeUp, w.bao); strings.ReplaceAll(got, bao.ID, "ID") != strings.ReplaceAll(none, madeUp, "ID") {
		t.Errorf("the copy to Bao, taken out: %s\na made-up one: %s", got, none)
	}
	if got := w.host.answer(t, "GET", "/api/v1/shared", w.bao) + w.host.answer(t, "GET", "/api/v1/shared?what=original,copy,page&pages=true", w.bao); strings.Contains(got, bao.ID) {
		t.Errorf("Bao's lists still name the copy: %s", got)
	}
}
