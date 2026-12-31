package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// invitedBrowser is a browser at an invite link, with the cookies its tabs share.
type invitedBrowser struct {
	h     *harness
	http  *http.Client
	token string
}

func newInvitedBrowser(t *testing.T, h *harness, token string) *invitedBrowser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	must(t, err)
	return &invitedBrowser{h: h, http: &http.Client{Jar: jar}, token: token}
}

func (b *invitedBrowser) post(t *testing.T, path string, in, out any) (int, spec.ErrorBody) {
	t.Helper()
	body, err := json.Marshal(in)
	must(t, err)
	res, err := b.http.Post(b.h.srv.URL+path, "application/json", bytes.NewReader(body))
	must(t, err)
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 {
		var e spec.Error
		must(t, json.NewDecoder(res.Body).Decode(&e))
		return res.StatusCode, e.Error
	}
	must(t, json.NewDecoder(res.Body).Decode(out))
	return res.StatusCode, spec.ErrorBody{}
}

// check opens the link in a tab.
func (b *invitedBrowser) check(t *testing.T, want int, joined bool) spec.ErrorBody {
	t.Helper()
	var out struct{ Joined bool }
	code, e := b.post(t, linksPath+"/check", map[string]string{"token": b.token}, &out)
	if code != want || out.Joined != joined {
		t.Errorf("check: %d, joined %v; want %d, %v", code, out.Joined, want, joined)
	}
	return e
}

// join presses Join in a tab; it returns who is signed in then.
func (b *invitedBrowser) join(t *testing.T, want int) string {
	t.Helper()
	var out spec.InviteJoinOutput
	if code, e := b.post(t, linksPath+"/join", map[string]string{"token": b.token, "name": "Bo"}, &out); code != want {
		t.Errorf("join: %d %s, want %d", code, e.Message, want)
	}
	return b.me(t)
}

func (b *invitedBrowser) me(t *testing.T) string {
	t.Helper()
	res, err := b.http.Get(b.h.srv.URL + "/api/v1/me")
	must(t, err)
	defer func() { _ = res.Body.Close() }()
	var me spec.Me
	if res.StatusCode == http.StatusOK {
		must(t, json.NewDecoder(res.Body).Decode(&me))
	}
	return me.OwnerID
}

func newLinkToken(t *testing.T, h *harness, by string, people int) string {
	t.Helper()
	var out struct{ Link string }
	h.mustCall(t, "POST", linksPath, by, map[string]int{"people": people}, &out)
	return strings.TrimPrefix(out.Link, h.BaseURL+"/signin/email#token=")
}

// A second tab with the same invitation opens the account the first one made.
func TestInviteLinkInASecondTab(t *testing.T) {
	for _, people := range []int{1, 3} {
		h := newHarness(t)
		_, owner := h.Public(t)
		b := newInvitedBrowser(t, h, newLinkToken(t, h, owner, people))
		b.check(t, 200, false) // both tabs show the form
		bo := b.join(t, 200)
		if bo == "" {
			t.Fatal("nobody is signed in after joining")
		}
		if again := b.join(t, 200); again != bo {
			t.Errorf("a link for %d: the second tab joined as %q, want the first one's %q", people, again, bo)
		}
		b.check(t, 200, true) // opened only now
		if accounts, err := h.Accounts.Accounts(t.Context()); err != nil || len(accounts.Accounts) != 2 {
			t.Errorf("a link for %d: %d accounts, %v; want the owner and one member", people, len(accounts.Accounts), err)
		}
	}
}

// Only the session that joined with this very invitation opens the account.
func TestInviteLinkJoinedByTheSessionOfAnother(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	used, other := newLinkToken(t, h, owner, 1), newLinkToken(t, h, owner, 1)
	bo := newInvitedBrowser(t, h, used)
	bo.join(t, 200)

	stranger := newInvitedBrowser(t, h, used)
	stranger.check(t, 404, false)
	if who := stranger.join(t, 404); who != "" {
		t.Errorf("another browser is signed in as %q", who)
	}

	ana := newInvitedBrowser(t, h, other)
	id := ana.join(t, 200)
	ana.token = used
	ana.check(t, 404, false)
	if who := ana.join(t, 404); who != id {
		t.Errorf("the member of another invitation is now %q, want still %q", who, id)
	}

	// Signed out: the session that came from the invitation is over.
	req, err := http.NewRequest(http.MethodPost, h.srv.URL+"/api/v1/auth/logout", http.NoBody)
	must(t, err)
	for _, c := range bo.http.Jar.Cookies(req.URL) {
		if c.Name == "cadenza_csrf" {
			req.Header.Set(httpapi.HeaderCSRF, c.Value)
		}
	}
	res, err := bo.http.Do(req)
	must(t, err)
	must(t, res.Body.Close())
	if who := bo.me(t); who != "" {
		t.Fatalf("still signed in as %q after signing out (%d)", who, res.StatusCode)
	}
	bo.check(t, 404, false)
	bo.join(t, 404)
}
