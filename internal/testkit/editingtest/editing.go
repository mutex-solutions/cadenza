package editingtest

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/catalog"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Run gives each scenario an empty database and its own pair of agents.
func Run(t *testing.T, open func(*testing.T) storetest.Store) {
	for name, test := range map[string]func(*testing.T, *desk){
		"MakerAfterClear":     makerAfterClear,
		"RecipientRemoved":    recipientRemoved,
		"TwoCopiesOneSession": twoCopiesOneSession,
		"QuestionIsNotAnEdit": questionIsNotAnEdit,
		"RedirectedAnswer":    redirectedAnswer,
		"ReviewReplaced":      reviewReplaced,
		"CanvasAutosave":      canvasAutosave,
		"CanvasRender":        canvasRender,
		"InvitedAfterClear":   invitedAfterClear,
		"HiddenAndArchived":   hiddenAndArchived,
		"RemoveEditor":        removeEditor,
		"MakerHandoff":        makerHandoff,
		"DifferentAsker":      differentAsker,
		"SameBase":            sameBase,
		"OldCLI":              oldCLI,
		"OwnNoteSaved":        ownNoteSaved,
		"OwnNoteRace":         ownNoteRace,
		"OwnNoteCommented":    ownNoteCommented,
		"OwnNoteOutOfReach":   ownNoteOutOfReach,
	} {
		t.Run(name, func(t *testing.T) { test(t, newDesk(t, open(t))) })
	}
}

type client struct {
	handler        http.Handler
	token, session string
}

type desk struct {
	deps                 library.Deps
	person               kernel.OwnerID
	owner, maker, editor client
	env                  *testkit.Env
	machine, laptop      string
}

func newDesk(t *testing.T, s storetest.Store) *desk {
	t.Helper()
	clock, bus := kernel.NewFakeClock(testkit.Start), eventlog.NewBus(0)
	env := &testkit.Env{Clock: clock, Access: access.NewService(s.Access(), clock, bus),
		Signin: access.NewSignin(access.SigninDeps{Store: s.Access(), Clock: clock, Pub: bus})}
	fs := files.NewService(s.Files(), testkit.NewBlobs(), clock)
	cat := catalog.NewService(s.Catalog(), testkit.Markdown{}, clock)
	perm := permission.NewService(permission.Deps{Store: s.Permission(), Artifacts: library.Artifacts{Store: s.Library()},
		Sessions: env.Access, Clock: clock, Publisher: bus})
	deps := library.Deps{Store: s.Library(), Files: fs, Templates: cat, Renderer: testkit.Markdown{},
		Clock: clock, Publisher: bus, Permissions: perm, Sessions: env.Access}
	lib := library.NewService(deps)
	api := httpapi.New(httpapi.Deps{Access: env.Access, Signin: env.Signin, Files: fs, Catalog: cat, Library: lib,
		Sharing:   sharing.NewService(sharing.Deps{Store: s.Sharing(), Artifacts: lib, Clock: clock, Publisher: bus}),
		FileShare: fileshare.NewService(fileshare.Deps{Settings: s.Settings()}), Permission: perm,
		Events: s.Events(), Bus: bus, Clock: clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	t.Cleanup(api.StopStreams)
	person, token := env.Owner(t)
	d := &desk{deps: deps, person: person, owner: client{handler: api, token: token}, env: env, machine: env.Machine(t, "desk")}
	d.maker = d.agent(t, d.machine, "author")
	d.laptop = env.Machine(t, "laptop")
	d.editor = d.agent(t, d.laptop, "editor")
	return d
}

func (d *desk) agent(t *testing.T, machine, name string) client {
	t.Helper()
	token, a := d.env.Session(t, machine, name)
	return client{handler: d.owner.handler, token: token, session: a.SessionID}
}

type fields map[string]any

func (c client) send(t *testing.T, method, path string, in any) *httptest.ResponseRecorder {
	t.Helper()
	return c.prepare(t, method, path, in)()
}

func (c client) prepare(t *testing.T, method, path string, in any) func() *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(data)
	}
	r := httptest.NewRequestWithContext(t.Context(), method, "/api/v1/"+path, body)
	r.Header.Set("Authorization", "Bearer "+c.token)
	r.Header.Set("Content-Type", "application/json")
	return func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c.handler.ServeHTTP(w, r)
		return w
	}
}

func (c client) call(t *testing.T, method, path string, in, out any) {
	t.Helper()
	w := c.send(t, method, path, in)
	if w.Code/100 != 2 {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}

func note(thread, text string, base int) fields {
	in := fields{"title": "Plan", "retry_id": text, "attachments": []fields{{"template": "note", "data": fields{"body": text}}}}
	if thread == "" {
		in["new_thread"] = true
	} else {
		in["thread_id"] = thread
	}
	if base != 0 {
		in["base_version"] = base
	}
	return in
}

func (d *desk) allow(t *testing.T, thread string) string {
	t.Helper()
	var grant spec.GrantOutput
	d.owner.call(t, "POST", "grants", fields{"artifact_id": thread, "scope": "session", "subject_id": d.editor.session, "can_edit": true}, &grant)
	if grant.GrantID == "" {
		t.Fatal("missing session grant id")
	}
	return grant.GrantID
}

func (d *desk) share(t *testing.T) spec.ShowOutput {
	t.Helper()
	var first spec.ShowOutput
	d.maker.call(t, "POST", "posts", note("", "start", 0), &first)
	d.allow(t, first.ThreadID)
	return first
}
