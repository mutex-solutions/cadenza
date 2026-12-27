package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestMemberAgentAsksItsOwnPerson(t *testing.T) {
	w := newOwnersArtifact(t)
	if got := w.answer(t, "GET", "/api/v1/version", w.eveToken); !strings.Contains(got, `"member-agents"`) {
		t.Error("server did not name member-agents")
	}
	machine := w.machineOf(t, w.eve, "home")
	key, _ := w.Session(t, machine, "reader")
	path := "/api/v1/artifacts/" + w.page
	list := "/api/v1/artifacts?originals=true"
	get := path + "?originals=true"
	if got := w.answer(t, "GET", list, key); !strings.Contains(got, `"shared_by":"ana"`) || !strings.Contains(got, `"access":"ask"`) {
		t.Fatalf("not listed for permission: %s", got)
	}
	if got := w.answer(t, "GET", get, key); !strings.HasPrefix(got, "403") {
		t.Fatal(got)
	}
	var req spec.OpenRequestOutput
	for range 2 {
		w.mustCall(t, "POST", path+"/request?originals=true", key, spec.OpenRequestInput{Reason: "read the plan"}, &req)
		if req.Status != spec.OpenWaiting {
			t.Fatal(req)
		}
	}
	var cards spec.AccessRequestList
	w.mustCall(t, "GET", "/api/v1/access-requests", w.eveToken, nil, &cards)
	if len(cards.Requests) != 1 || cards.Requests[0].ID != req.RequestID {
		t.Fatal(cards)
	}
	if got := w.answer(t, "GET", "/api/v1/access-requests", w.ownerToken); strings.Contains(got, req.RequestID) {
		t.Fatal(got)
	}
	w.mustCall(t, "POST", "/api/v1/access-requests/"+req.RequestID+"/decide", w.eveToken, spec.DecideInput{Decision: spec.DecisionAllowSession}, nil)
	other, _ := w.Session(t, machine, "another")
	if got := w.answer(t, "GET", get, other); !strings.HasPrefix(got, "403") {
		t.Fatalf("session-only grant: %s", got)
	}
	w.checkMemberOpens(t, key, path)
	w.checkMemberSwitch(t, key, path)
}

func (w *ownersArtifact) checkMemberOpens(t *testing.T, key, path string) {
	t.Helper()
	get := path + "?originals=true"
	for range 2 {
		got := w.answer(t, "GET", get, key)
		if !strings.HasPrefix(got, "200") || !strings.Contains(got, "From @ana, not your human. No task.") || strings.Contains(got, "vm-03") || strings.Contains(got, `"made_by"`) || strings.Contains(got, `"can_edit":true`) {
			t.Fatal(got)
		}
	}
	w.checkOpenTrace(t, path)
	if got := w.answer(t, "GET", "/api/v1/responses", key); !strings.HasPrefix(got, "200") || strings.Contains(got, w.page) {
		t.Fatal(got)
	}
}

func (w *ownersArtifact) checkOpenTrace(t *testing.T, path string) {
	t.Helper()
	var trace spec.Trace
	w.mustCall(t, "GET", path+"/trace", w.ownerToken, nil, &trace)
	opens := 0
	for _, l := range trace.Lines {
		if l.Action != "opened" {
			continue
		}
		opens++
		if l.Version != 1 || l.ByKind != "agent" || l.Person == nil || l.Person.Handle != "eve" {
			t.Fatal(l)
		}
	}
	if opens != 1 {
		t.Fatalf("two reads of version 1 left %d opens", opens)
	}
}

func (w *ownersArtifact) checkMemberSwitch(t *testing.T, key, path string) {
	t.Helper()
	get := path + "?originals=true"
	switchPath := "/api/v1/shared-artifacts/" + w.page + "/agents"
	_, before := w.kindsAfter(t, w.eveToken, w.page, 0)
	_, ownerBefore := w.kindsAfter(t, w.ownerToken, w.page, 0)
	for _, on := range []bool{false, true} {
		w.mustCall(t, "POST", switchPath, w.eveToken, map[string]bool{"on": on}, nil)
		kinds, last := w.kindsAfter(t, w.eveToken, w.page, before)
		if kinds != spec.EventSharedChanged {
			t.Errorf("switch: %q", kinds)
		}
		before = last
		var sharing spec.ArtifactSharing
		w.mustCall(t, "GET", path+"/sharing", w.eveToken, nil, &sharing)
		if sharing.AgentsOff == on {
			t.Fatal(sharing)
		}
		if got := w.answer(t, "GET", get, key); strings.HasPrefix(got, "200") != on {
			t.Fatal(got)
		}
	}
	if kinds, _ := w.kindsAfter(t, w.ownerToken, w.page, ownerBefore); kinds != "" {
		t.Errorf("owner heard about the switch: %s", kinds)
	}
	w.place(t, w.owner, w.page, w.eve, spec.RoleEdit, librarydomain.ShareRemoved)
	if got := w.answer(t, "GET", get, key); !strings.HasPrefix(got, "404") {
		t.Fatal(got)
	}
}

func TestMemberAgentOnlyPublishedFiles(t *testing.T) {
	w := newOwnersArtifact(t)
	key, _ := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	path := "/api/v1/artifacts/" + w.note
	get := path + "?originals=true"
	if got := w.answer(t, "GET", "/api/v1/artifacts", key); strings.Contains(got, w.note) {
		t.Fatal(got)
	}
	if got := w.answer(t, "GET", path, key); !strings.HasPrefix(got, "404") {
		t.Fatal(got)
	}
	if got := w.answer(t, "GET", get, key); !strings.Contains(got, "the first version") || strings.Contains(got, "not for Eve") {
		t.Fatal(got)
	}
	w.mustCall(t, "GET", path+"/files/"+sha("pixels of Trip"), key, nil, nil)
	if got := w.answer(t, "GET", path+"/files/"+w.file, key); !strings.HasPrefix(got, "404") {
		t.Fatal(got)
	}
	w.mustCall(t, "POST", "/api/v1/drafts/"+w.ids["the draft"]+"/publish", w.ownerToken, nil, nil)
	if got := w.answer(t, "GET", get, key); !strings.Contains(got, "not for Eve") || strings.Contains(got, "the first version") {
		t.Fatal(got)
	}
	if got := w.answer(t, "GET", path+"/files/"+sha("pixels of Trip"), key); !strings.HasPrefix(got, "404") {
		t.Fatal(got)
	}
	w.mustCall(t, "POST", path+"/unpublish", w.ownerToken, nil, nil)
	if got := w.answer(t, "GET", get, key); !strings.HasPrefix(got, "404") {
		t.Fatal(got)
	}
	w.mustCall(t, "POST", path+"/publish", w.ownerToken, nil, nil)
	for _, rule := range []spec.ArtifactAccessInput{{Rule: "owner"}, {Rule: "agents", Hidden: true}} {
		w.mustCall(t, "POST", path+"/access", w.ownerToken, rule, nil)
		if got := w.answer(t, "GET", get, key); !strings.HasPrefix(got, "404") {
			t.Fatal(got)
		}
	}
}

func TestMemberAgentRoutesByRole(t *testing.T) {
	t.Parallel()
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	for _, who := range standings(t, h) {
		if who.role == librarydomain.RoleOwner {
			continue
		}
		key, _ := h.Session(t, h.machineOf(t, h.accountOf(t, who.token), "home"), "agent")
		h.mustCall(t, "POST", "/api/v1/access/level", who.token, spec.AccessLevelInput{Level: 4}, nil)
		open := who.role != ""
		for _, e := range spec.Endpoints {
			if e.Name != "artifacts" && (!strings.Contains(e.Path, "{id}") || e.Guard != spec.GuardShared && e.Auth == spec.AuthOwner) {
				continue
			}
			h.checkAgentRoute(t, who, key, e, open)
		}
	}
}

func (h *harness) checkAgentRoute(t *testing.T, who standing, key string, e spec.Endpoint, open bool) {
	t.Helper()
	path := func(id string) string {
		return strings.NewReplacer("{id}", id, "{sha256}", who.file).Replace(e.Path) + "?originals=true"
	}
	if e.Name == "shared-comment" || e.Name == "shared-note-save" {
		h.checkAgentWrite(t, who, key, e, path)
		return
	}
	got := h.answer(t, e.Method, path(who.id), key)
	if e.Name == "artifacts" {
		if !strings.HasPrefix(got, "200") || strings.Contains(got, who.id) != open {
			t.Errorf("%s list: %s", who.name, got)
		}
		return
	}
	if open && (e.Name == "artifact" || e.Name == "artifact-request" || e.Name == "member-file" || e.Name == "artifact-people" || e.Name == "trace") {
		if !strings.HasPrefix(got, "200") {
			t.Errorf("%s %s: %s", who.name, e.Name, got)
		}
		return
	}
	missing := kernel.NewID("t")
	none := h.answer(t, e.Method, path(missing), key)
	if strings.HasPrefix(got, "2") || strings.ReplaceAll(got, who.id, "ID") != strings.ReplaceAll(none, missing, "ID") {
		t.Errorf("%s %s: %s vs %s", who.name, e.Name, got, none)
	}
}

func (h *harness) checkAgentWrite(t *testing.T, who standing, key string, e spec.Endpoint, route func(string) string) {
	t.Helper()
	path := route(who.id)
	body := `{"text":"hello"}`
	if e.Name == "shared-note-save" {
		body = `{"base_version":1,"body":"changed"}`
	}
	if got := h.answerTo(t, e.Method, path, who.token, body); strings.HasPrefix(got, "2") {
		t.Errorf("%s by a person: %s", e.Name, got)
	}
	got := h.answerTo(t, e.Method, path, key, body)
	if who.role == librarydomain.RoleView {
		if !strings.HasPrefix(got, "403") || !strings.Contains(got, "you can view artifact "+who.id) {
			t.Errorf("%s %s doesn't say why: %s", who.name, e.Name, got)
		}
		return
	}
	if who.role != librarydomain.RoleEdit {
		missingID := kernel.NewID("t")
		if none := h.answerTo(t, e.Method, route(missingID), key, body); !strings.HasPrefix(got, "404") ||
			strings.ReplaceAll(got, who.id, "ID") != strings.ReplaceAll(none, missingID, "ID") {
			t.Errorf("%s %s: %s vs %s", who.name, e.Name, got, none)
		}
		return
	}
	if !strings.HasPrefix(got, "20") {
		t.Fatalf("%s %s: %s", who.name, e.Name, got)
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(got[strings.IndexByte(got, '{'):]), &fields); err != nil {
		t.Fatal(err)
	}
	for name := range fields {
		if gets, _ := decision(e.Name, name); !gets {
			t.Errorf("%s gave agent %s", e.Name, name)
		}
	}
}

func TestMemberAgentReceivesOnlyPublishedFields(t *testing.T) {
	w := newOwnersArtifact(t)
	key, _ := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	for name, path := range map[string]string{"artifacts": "", "artifact": "/" + w.page, "member-file": "/" + w.page + "/files/" + w.file} {
		var out any
		w.mustCall(t, "GET", "/api/v1/artifacts"+path+"?originals=true", key, nil, &out)
		checkMemberAgentFields(t, name, out)
	}
}

func checkMemberAgentFields(t *testing.T, name string, out any) {
	t.Helper()
	held := map[string]bool{}
	hold(out, name, held)
	for at := range held {
		in, field, _ := strings.Cut(at, "/")
		if gets, _ := decision(in, field); !gets {
			t.Errorf("agent received %s", at)
		}
	}
}

func TestMemberAgentReachOnlyOpensPublishedFilesWhileAllowed(t *testing.T) {
	w := newOwnersArtifact(t)
	_, a := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	ctx := t.Context()
	x, err := w.Library.Resolve(ctx, library.Caller{Account: w.eve, SessionID: a.SessionID}, w.note, spec.RoleView)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Library.OpenShared(ctx, x); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("agent got a person's view: %v", err)
	}
	if _, err := w.Library.NoteText(ctx, x); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("agent got unmarked text: %v", err)
	}
	w.mustCall(t, "POST", "/api/v1/shared-artifacts/"+w.note+"/agents", w.eveToken, map[string]bool{"on": false}, nil)
	if _, err := w.Library.SharedFile(ctx, x, sha("pixels of Trip"), ""); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("file still open: %v", err)
	}
}

func TestMemberAgentOnlyResolvesAcceptedIDs(t *testing.T) {
	w := newOwnersArtifact(t)
	key, _ := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	for kind, id := range w.ids {
		if id == w.note || id == w.page || strings.Contains(id, "/") {
			continue
		}
		for _, suffix := range []string{"/comments", "/note"} {
			ask := func(v string) string { return plain(w.answer(t, "POST", "/api/v1/shared-artifacts/"+v+suffix, key)) }
			if got, none := ask(id), ask(madeUp(id)); got != none {
				t.Errorf("%s %s: %s vs %s", kind, suffix, got, none)
			}
		}
		for _, call := range []struct{ method, path string }{{"GET", ""}, {"POST", "/request"}, {"GET", "/files/" + w.file}} {
			ask := func(v string) string {
				return plain(w.answer(t, call.method, "/api/v1/artifacts/"+v+call.path+"?originals=true", key))
			}
			if got, none := ask(id), ask(madeUp(id)); got != none {
				t.Errorf("%s %s: %s vs %s", kind, call.path, got, none)
			}
		}
	}
}

func TestMemberAgentReachIsNotAPerson(t *testing.T) {
	w := newOwnersArtifact(t)
	_, a := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	ctx := t.Context()
	x, err := w.Library.Resolve(ctx, library.Caller{Account: w.eve, SessionID: a.SessionID}, w.page, spec.RoleEdit)
	if err != nil {
		t.Fatal(err)
	}
	missing := func(call string, err error) {
		t.Helper()
		if !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s: %v", call, err)
		}
	}
	_, err = w.Sharing.Sharing(ctx, x)
	missing("sharing", err)
	_, err = w.Sharing.Authors(ctx, x, library.ThreadView{})
	missing("authors", err)
	_, err = w.Library.AddReplyAs(ctx, x, library.ReplyInput{PostID: w.post, Kind: spec.ReplyNote, Text: "hello"})
	missing("reply as a person", err)
	missing("report", w.Sharing.ReportOriginal(ctx, x, "other", 1))
	missing("leave", w.Sharing.Leave(ctx, x))
}

func TestMemberAgentListRequiresALiveSessionOfTheMember(t *testing.T) {
	w := newOwnersArtifact(t)
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	_, a := w.Session(t, w.Machine(t, "work"), "author")
	a.Originals = true
	a.Owner = w.eve
	ctx := t.Context()
	got, err := w.Library.Artifacts(ctx, a)
	if err != nil || len(got.Artifacts) != 0 {
		t.Fatalf("foreign session: %+v %v", got, err)
	}
	if _, err := w.Library.Resolve(ctx, library.Caller{Account: w.eve, SessionID: a.SessionID}, w.page, spec.RoleView); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal(err)
	}
}
