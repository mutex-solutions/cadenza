package httpapi_test

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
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
	var body io.Reader
	if method != http.MethodGet {
		body = strings.NewReader("{}")
	}
	req, err := http.NewRequestWithContext(t.Context(), method, h.srv.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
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

// ownIDs is one id of each kind that the account's lists name.
func (h *harness) ownIDs(t *testing.T, token string) map[string]string {
	t.Helper()
	ids := map[string]string{}
	for _, e := range ownerCalls(false) {
		for _, m := range anID.FindAllStringSubmatch(h.answer(t, e.Method, e.Path, token), -1) {
			ids[m[2]] = m[1]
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
