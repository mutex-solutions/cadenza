package httpapi_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const findPath = "/api/v1/people/find"

// Only a person who is signed in can look for people: no key of an agent, a
// computer or another server can, whoever's it is.
func TestOnlyPeopleFindPeople(t *testing.T) {
	w := newWorld(t)
	owner, session := w.host.Owner(t)
	w.host.Handle(t, owner, "olga")
	machine := w.host.Machine(t, "vm")
	agent, _ := w.host.Session(t, machine, "s1")
	var key spec.HostKeyOutput
	w.host.mustCall(t, "POST", "/api/v1/host-keys", w.ana, spec.HostKeyInput{Label: "Office"}, &key)
	for name, token := range map[string]string{"an agent": agent, "a computer": machine, "a server": key.Key, "nobody": ""} {
		if code, _ := w.host.call(t, "GET", findPath+"?q=bao", token, nil, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, code)
		}
		for i := range spec.Endpoints {
			e := &spec.Endpoints[i]
			if !tellsOfPeople(e) {
				continue
			}
			path := strings.ReplaceAll(e.Path, "{id}", string(w.baoID))
			if code, _ := w.host.call(t, e.Method, path, token, map[string]string{}, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
				t.Errorf("%s: %s answers %d", name, e.Name, code)
			}
		}
	}
	w.host.mustCall(t, "GET", findPath+"?q=bao", session, nil, nil)
}

func TestAgentCommandsCannotSearchTheDirectory(t *testing.T) {
	for i := range spec.Endpoints {
		if e := &spec.Endpoints[i]; tellsOfPeople(e) && e.Agent {
			t.Errorf("%s is an agent's", e.Name)
		}
	}
	for i := range spec.Commands {
		c := &spec.Commands[i]
		if c.Name == "people" && c.Usage == "people ID" && len(c.Flags) == 0 {
			continue
		} // One readable artifact, never the directory.
		if strings.Contains(c.Name, "people") || strings.Contains(c.Name, "handle") {
			t.Errorf("the CLI and MCP have %s", c.Name)
		}
	}
}

// tellsOfPeople picks the calls whose answer tells of the people here: the
// people pages, the accounts and how an account appears on a source.
func tellsOfPeople(e *spec.Endpoint) bool {
	return strings.HasPrefix(e.Path, "/api/v1/people") || strings.HasPrefix(e.Path, "/api/v1/accounts") || e.Name == "share-host-handle"
}

func TestFindingPeopleOverHTTP(t *testing.T) {
	e := testkit.New(t)
	e.Sharing = sharing.NewService(sharing.Deps{Store: e.Store.Sharing(), Artifacts: e.Library, Files: e.Files, Renderer: testkit.Markdown{},
		Mailer: e.Mail, Accounts: e.Accounts, Clock: e.Clock, Publisher: e.Bus, BaseURL: e.BaseURL, OffersEverybody: true})
	h := harnessFor(t, e, nil)
	_, ana := h.Person(t, "ana")
	h.Person(t, "bao")
	var found spec.PeopleFound
	h.mustCall(t, "GET", findPath+"?q=BA", ana, nil, &found)
	if len(found.People) != 1 || found.People[0].Handle != "bao" || found.People[0].ID == "" || found.People[0].Known {
		t.Fatalf("%+v", found)
	}
	found = spec.PeopleFound{}
	h.mustCall(t, "GET", findPath+"?q=nobody", ana, nil, &found)
	if found.People == nil {
		t.Error("nobody is null, not an empty list")
	}
	var codes []int
	for range 60 {
		code, _ := h.call(t, "GET", findPath+"?q=b", ana, nil, nil)
		codes = append(codes, code)
	}
	if !slices.Contains(codes[:58], http.StatusOK) || slices.Contains(codes[:58], http.StatusTooManyRequests) || codes[59] != http.StatusTooManyRequests {
		t.Fatalf("answers in a minute %v", codes)
	}
}

// What a request shows of the sender's handles, and what an answer says of
// the reader's, travel in the contract's names. An app from before the field
// "as" accepts all the same.
func TestHandlesOverHTTP(t *testing.T) {
	w := newWorld(t)
	_, mai := w.host.Member(t, "mai@x.vn", account.RoleMember)
	w.host.Person(t, "dung")
	var p spec.PeopleSettings
	w.host.mustCall(t, "GET", "/api/v1/people", mai, nil, &p)
	if p.Handle != "" || p.Suggested != "mai" || p.SuggestedFrom != spec.SuggestedFromEmail || !p.AskHandle || p.PeopleField != spec.PeopleFieldKnown {
		t.Fatalf("%+v", p)
	}
	handle := "bao"
	code, e := w.host.call(t, "POST", "/api/v1/people", mai, spec.PeopleInput{Handle: &handle}, nil)
	if code != http.StatusConflict || e.Reason != "handle_not_free" || len(e.Free) != 2 || e.Message != "@bao is not free here" {
		t.Fatalf("a taken handle: %d %+v", code, e)
	}
	id := w.requestTo(t, mai, "mai@x.vn")
	in := map[string]string{"decision": sharingdomain.ShareAcceptOnce, "as": "bao"}
	if code, e = w.host.call(t, "POST", "/api/v1/shared/"+id+"/decide", mai, in, nil); code != http.StatusConflict || e.Reason != "handle_not_free" {
		t.Fatalf("accepted as somebody else: %d %+v", code, e)
	}
	in["as"] = "mai.tran"
	w.host.mustCall(t, "POST", "/api/v1/shared/"+id+"/decide", mai, in, nil)
	w.host.mustCall(t, "POST", "/api/v1/shared/"+w.requestTo(t, mai, "mai@x.vn")+"/decide", mai, map[string]string{"decision": sharingdomain.ShareAcceptOnce}, nil)
	w.host.mustCall(t, "GET", "/api/v1/people", mai, nil, &p)
	if p.Handle != "mai.tran" {
		t.Fatalf("after accepting %+v", p)
	}
	var there spec.SourceHandle
	w.home.mustCall(t, "GET", "/api/v1/share-hosts/"+w.hostID+"/handle", w.owner, nil, &there)
	if there.Handle != "ana" || there.Server == "" {
		t.Fatalf("the source's handle %+v", there)
	}
}

// requestTo sends something of Home's owner to email and returns the request
// that waits for token, whose email it is.
func (w *world) requestTo(t *testing.T, token, email string) string {
	t.Helper()
	thread := w.post(t, "Plan", "")
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+thread+"/send", w.owner, spec.SendInput{HostID: w.hostID, To: email}, nil)
	var got spec.SharedList
	w.host.mustCall(t, "GET", "/api/v1/shared", token, nil, &got)
	for _, it := range got.Items {
		if it.State == sharingdomain.ShareRequest {
			return it.ID
		}
	}
	t.Fatalf("no request in %+v", got.Items)
	return ""
}
