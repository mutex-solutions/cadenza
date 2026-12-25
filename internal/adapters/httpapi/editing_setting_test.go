package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

const agentsEditPath = "/api/v1/access/agents-edit"

// agentsEditWork is an artifact, its maker's key, and another session on the
// maker's computer, which reads it at the default level.
type agentsEditWork struct {
	*harness
	owner, maker, near string
	nearActor          library.Actor
	art                string
}

func newAgentsEditWork(t *testing.T) agentsEditWork {
	t.Helper()
	w := agentsEditWork{harness: newHarness(t)}
	_, w.owner = w.Owner(t)
	vm := w.Machine(t, "vm-03")
	w.maker, _ = w.Session(t, vm, "s1")
	w.near, w.nearActor = w.Session(t, vm, "s2")
	page := media.FileRef{SHA256: sha("page"), Size: 4, Type: media.TypeHTML, Name: "page.html"}
	for _, key := range []string{w.maker, w.near} {
		w.upload(t, key, page, []byte("page"))
	}
	var first spec.ShowOutput
	w.mustCall(t, "POST", "/api/v1/posts", w.maker, spec.ShowInput{Title: "Fix checkout", NewThread: true, RetryID: "one",
		Attachments: []spec.Attachment{{File: &page}}}, &first)
	w.art = first.ThreadID
	return w
}

// choose sets the account's choice as the owner.
func (w agentsEditWork) choose(t *testing.T, v string) {
	t.Helper()
	var after spec.AccessSettings
	w.mustCall(t, "POST", agentsEditPath, w.owner, spec.AgentsEditInput{AgentsEdit: v}, &after)
	if after.AgentsEdit != v || after.Level != spec.LevelSameMachine {
		t.Fatalf("the answer to choosing %q: %+v", v, after)
	}
}

// Until the person chooses, agents edit only their own work. Only the person
// chooses, and only what exists.
func TestAgentsMayEditIsThePersonsChoice(t *testing.T) {
	w := newAgentsEditWork(t)
	settled := func() {
		t.Helper()
		var settings map[string]any
		w.mustCall(t, "GET", "/api/v1/access", w.owner, nil, &settings)
		if settings["agents_edit"] != "own" {
			t.Fatalf("nobody chose: %v", settings)
		}
	}
	settled()
	for name, key := range map[string]string{"the maker": w.maker, "another agent": w.near} {
		if code, _ := w.call(t, "POST", agentsEditPath, key, spec.AgentsEditInput{AgentsEdit: spec.AgentsEditEachOther}, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
			t.Fatalf("%s set it: %d", name, code)
		}
	}
	if code, e := w.call(t, "POST", agentsEditPath, w.owner, spec.AgentsEditInput{AgentsEdit: "everybody"}, nil); code != http.StatusBadRequest || !strings.Contains(e.Fix, "each_other") {
		t.Fatalf("a choice that does not exist: %d %+v", code, e)
	}
	settled()
}

// Another session's post is refused, naming the way to ask, while agents edit
// only their own work, and stored while they edit each other's.
func TestAgentsMayEditDecidesAPost(t *testing.T) {
	w := newAgentsEditWork(t)
	refused := func(when string, base int) {
		t.Helper()
		code, e, _ := addVersion(t, w.harness, w.near, w.art, when, base)
		if code != http.StatusForbidden || !strings.Contains(e.Fix, "cadenza open "+w.art+" --edit") {
			t.Fatalf("%s: %d %+v", when, code, e)
		}
	}
	refused("before anybody chose", 1)
	w.choose(t, spec.AgentsEditEachOther)
	if code, e, out := addVersion(t, w.harness, w.near, w.art, "mine", 1); code >= 300 || out.Version != 2 {
		t.Fatalf("its version: %d %+v %+v", code, e, out)
	}
	w.choose(t, spec.AgentsEditOwn)
	refused("back to own work", 2)
}

// With each other's work on, asking to edit is answered at once, the session
// reads that it can edit, and the person sees it among the editors.
func TestAgentsMayEditIsSaidEverywhere(t *testing.T) {
	w := newAgentsEditWork(t)
	w.choose(t, spec.AgentsEditEachOther)
	var req spec.OpenRequestOutput
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.art+"/request", w.near, spec.OpenRequestInput{Edit: true}, &req)
	if req.Status != spec.OpenEditable || req.Wants != spec.WantsEdit || req.RequestID != "" {
		t.Fatalf("asking to edit: %+v", req)
	}
	var read map[string]any
	w.mustCall(t, "GET", "/api/v1/artifacts/"+w.art, w.near, nil, &read)
	if read["can_edit"] != true {
		t.Fatalf("it reads %v", read["can_edit"])
	}
	var access struct {
		Maker   map[string]any   `json:"maker"`
		Editors []map[string]any `json:"editors"`
	}
	w.mustCall(t, "GET", "/api/v1/artifacts/"+w.art+"/access", w.owner, nil, &access)
	if len(access.Editors) != 2 || access.Editors[0]["by"] != "maker" || access.Editors[1]["by"] != "setting" ||
		access.Editors[1]["session_id"] != w.nearActor.SessionID || access.Maker["session_id"] != access.Editors[0]["session_id"] {
		t.Fatalf("who can edit: %+v", access)
	}
}
