package httpapi_test

import (
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/adapters/publicpage"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// answer is what a call says, status first.
func (h *harness) answer(t *testing.T, method, path, token string) string {
	t.Helper()
	return h.answerTo(t, method, path, token, "{}")
}

// answerTo is answer for a call that sends in, unless it is a GET.
func (h *harness) answerTo(t *testing.T, method, path, token, in string) string {
	t.Helper()
	var body io.Reader
	if method != http.MethodGet {
		body = strings.NewReader(in)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, h.srv.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(spec.HeaderAppShows, spec.ShowsAuthors)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := h.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.Status + " " + string(b)
}

// ownerCalls are the calls of a signed-in person, those about one thing or
// the lists.
func ownerCalls(aboutOne bool) []spec.Endpoint {
	var out []spec.Endpoint
	for _, e := range spec.Endpoints {
		list := e.Method == http.MethodGet && !strings.Contains(e.Path, "{") && !strings.HasSuffix(e.Path, "/stream") && e.Name != "account-export"
		// A person's id is no secret: whoever has a profile can be found by
		// their handle, allowed and blocked.
		one := strings.Contains(e.Path, "{id}") && strings.Count(e.Path, "{") == 1 && !strings.HasPrefix(e.Path, "/api/v1/people/")
		if e.Auth == spec.AuthOwner && (aboutOne && one || !aboutOne && list) {
			out = append(out, e)
		}
	}
	return out
}

var anID = regexp.MustCompile(`"(([a-z]+)_[a-z0-9]{12,})"`)

// ownIDs is one id of each kind that each of the account's lists names, by
// its prefix and the list.
func (h *harness) ownIDs(t *testing.T, token string) map[string]string {
	t.Helper()
	ids := map[string]string{}
	for _, e := range ownerCalls(false) {
		for _, m := range anID.FindAllStringSubmatch(h.answer(t, e.Method, e.Path, token), -1) {
			if !slices.Contains(slices.Collect(maps.Values(ids)), m[1]) {
				ids[m[2]+" of "+e.Name] = m[1]
			}
		}
	}
	return ids
}

// hurriedClock is an hour later each time it is asked, so no call meets a
// rate limit.
type hurriedClock struct{ hours atomic.Int64 }

func (c *hurriedClock) Now() time.Time {
	return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(c.hours.Add(1)) * time.Hour)
}

// To another account, an id that exists answers every call exactly as one
// that was made up.
func TestAnotherAccountsIDsLookMadeUp(t *testing.T) {
	t.Parallel()
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	owner, token := h.Public(t)
	_, stranger := h.Member(t, "mai@acme.dev", account.RoleMember)
	key, actor := h.Session(t, h.Machine(t, "vm-03"), "s-1")
	file := h.UploadAs(t, actor, "a.png", media.TypePNG, []byte("pixels"))
	shown, err := h.Library.Show(t.Context(), actor, library.ShowInput{Title: "Plan", Summary: "x", RetryID: "r1",
		Attachments: []library.AttachmentInput{{File: &file}}})
	if err != nil {
		t.Fatal(err)
	}
	h.Handle(t, owner, "ana")
	h.Person(t, "bao")
	if _, err := h.Sharing.Send(t.Context(), owner, shown.ThreadID, sharing.SendInput{To: "@bao"}); err != nil {
		t.Fatal(err)
	}
	h.mustCall(t, "POST", "/api/v1/questions", key, spec.AskInput{Text: "Ship it?", Why: "test", IfYes: "go", IfNo: "wait", RetryID: "q1"}, nil)
	h.mustCall(t, "POST", "/api/v1/drafts", token, spec.DraftInput{Title: "Notes", Body: "text"}, nil)

	ids := h.ownIDs(t, token)
	if len(ids) < 7 {
		t.Fatalf("only %d kinds of id to try: %v", len(ids), ids)
	}
	for _, e := range ownerCalls(true) {
		for kind, id := range ids {
			madeUp := kernel.NewID(kind)
			theirs := h.answer(t, e.Method, strings.Replace(e.Path, "{id}", id, 1), stranger)
			none := h.answer(t, e.Method, strings.Replace(e.Path, "{id}", madeUp, 1), stranger)
			if strings.ReplaceAll(theirs, id, "ID") != strings.ReplaceAll(none, madeUp, "ID") {
				t.Errorf("%s with the %s of another account: %s\nwith a made-up one: %s", e.Name, kind, theirs, none)
			}
		}
	}
}

// changing are the parts of a saved draft's answer that no two saves share.
var changing = regexp.MustCompile(`"(revision|updated_at)":[1-9]\d*`)

// An id that is taken answers like a free one where a caller may bring the
// id: ending a signed-in device, saving a new draft, and the page of a copy
// opened signed out.
func TestTakenIDsAnswerLikeFreeOnes(t *testing.T) {
	h := newHarness(t)
	owner, token := h.Public(t)
	stranger, strangerToken := h.Person(t, "bao")
	h.Handle(t, owner, "ana")
	_, actor := h.Session(t, h.Machine(t, "vm-03"), "s-1")
	file := h.UploadAs(t, actor, "a.png", media.TypePNG, []byte("pixels"))
	shown, err := h.Library.Show(t.Context(), actor, library.ShowInput{Title: "Plan", Summary: "x", RetryID: "r1",
		Attachments: []library.AttachmentInput{{File: &file}}})
	if err != nil {
		t.Fatal(err)
	}
	sent, err := h.Sharing.Send(t.Context(), owner, shown.ThreadID, sharing.SendInput{To: "@bao"})
	if err != nil {
		t.Fatal(err)
	}
	_, slug, found := strings.Cut(sent.Link, "/s/")
	if !found || slug == "" {
		t.Fatalf("the copy's link %q has no slug", sent.Link)
	}
	var devices spec.SigninDeviceList
	h.mustCall(t, "GET", "/api/v1/auth/devices", token, nil, &devices)
	draft := kernel.NewID("d")
	h.mustCall(t, "POST", "/api/v1/drafts", token, spec.DraftInput{NewID: draft, Title: "Mine", Body: "my text"}, nil)
	pages := publicpage.New(publicpage.Deps{Sharing: h.Sharing, Access: h.Access, Log: slog.New(slog.DiscardHandler),
		Cookie: httpapi.CookieName, AppURL: "https://app.cadenza.test/"})

	for name, c := range map[string]struct {
		taken, free string
		call        func(id string) string
	}{
		"end a device": {devices.Devices[0].ID, kernel.NewID("d"), func(id string) string {
			return h.answer(t, "DELETE", "/api/v1/auth/devices/"+id, strangerToken)
		}},
		"save a draft": {draft, kernel.NewID("d"), func(id string) string {
			return changing.ReplaceAllString(h.answerTo(t, "POST", "/api/v1/drafts", strangerToken,
				`{"new_id":"`+id+`","title":"Notes","body":"text","revision":0}`), "")
		}},
		"open a copy's page signed out": {slug, strings.TrimPrefix(kernel.NewID("x"), "x_"), func(id string) string {
			w := httptest.NewRecorder()
			pages.ServeHTTP(w, httptest.NewRequest("GET", "https://cadenza.test/s/"+id, nil))
			return w.Result().Status + " " + w.Body.String()
		}},
	} {
		if len(c.taken) != len(c.free) {
			t.Fatalf("%s: the free id %q has another shape than %q", name, c.free, c.taken)
		}
		taken, free := c.call(c.taken), c.call(c.free)
		if strings.ReplaceAll(taken, c.taken, "ID") != strings.ReplaceAll(free, c.free, "ID") {
			t.Errorf("%s, an id that is taken: %s\na free one: %s", name, taken, free)
		}
	}
	for who, want := range map[kernel.OwnerID]string{owner: "my text", stranger: "text"} {
		if d, err := h.Library.Draft(t.Context(), who, draft); err != nil || d.Body != want {
			t.Errorf("the draft of %s: %+v %v, want %q", who, d, err, want)
		}
	}
}
