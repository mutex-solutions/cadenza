package mcphttp_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// sharedWithEve is an artifact of ana's that eve was let into, and the MCP
// connection of an agent of eve's.
type sharedWithEve struct {
	*testkit.Env
	ana, eve kernel.OwnerID
	id       string
	mcp      *mcp.ClientSession
}

func newSharedDrawing(t *testing.T, role string) sharedWithEve {
	t.Helper()
	var w sharedWithEve
	e, srv, _ := setupDeps(t, func(e *testkit.Env, _ *mcphttp.Deps) {
		w.ana, _ = e.Public(t)
		e.Handle(t, w.ana, "ana")
	})
	w.Env = e
	w.eve, _ = e.Person(t, "eve")
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	w.id = postDrawing(t, e, author, harbour)
	w.share(t, w.id, role)
	w.mcp = connect(t, srv.URL, w.evesAgent(t))
	return w
}

func (w sharedWithEve) share(t *testing.T, id, role string) {
	t.Helper()
	if err := w.Store.Sharing().SaveSharePerson(t.Context(), sharing.SharePerson{Owner: w.ana, ArtifactID: id, Person: w.eve, Role: role,
		State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: testkit.Start, AcceptedAt: testkit.Start}); err != nil {
		t.Fatal(err)
	}
}

func (w sharedWithEve) evesAgent(t *testing.T) string {
	t.Helper()
	start, err := w.Access.PairStart(t.Context(), "home", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Access.PairApprove(t.Context(), w.eve, start.Code, "home"); err != nil {
		t.Fatal(err)
	}
	poll, err := w.Access.PairPoll(t.Context(), start.PairID, start.Secret)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := w.Session(t, poll.MachineKey, "reader")
	return key
}

// allow is eve allowing what her agents asked to open.
func (w sharedWithEve) allow(t *testing.T) {
	t.Helper()
	list, err := w.Permission.Requests(t.Context(), w.eve)
	if err != nil || len(list.Requests) == 0 {
		t.Fatalf("no request to allow: %+v %v", list, err)
	}
	for _, r := range list.Requests {
		if err := w.Permission.DecideRequest(t.Context(), w.eve, r.ID, spec.DecisionAllowSession); err != nil {
			t.Fatal(err)
		}
	}
}

// mentions reports what of the words out lacks.
func mentions(t *testing.T, when, out string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(out, w) {
			t.Errorf("%s: no %q in %s", when, w, out)
		}
	}
}

// refused is what a tool says to an agent it has to turn away.
func (w sharedWithEve) refused(t *testing.T, tool string, args map[string]any) string {
	t.Helper()
	out, isErr := call(t, w.mcp, tool, args)
	if !isErr {
		t.Fatalf("%s let the agent in: %s", tool, out)
	}
	return out
}

// closeToAgents is eve closing what is shared with her to her agents.
func (w sharedWithEve) closeToAgents(t *testing.T) {
	t.Helper()
	x, err := w.Library.Resolve(t.Context(), library.Caller{Account: w.eve}, w.id, librarydomain.RoleView)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Library.SetMemberAgents(t.Context(), x, false); err != nil {
		t.Fatal(err)
	}
}

// Agents of a person it is shared with never add versions. Asking for it says
// that and what they can do instead. Drawing answers the same for every id,
// so it gives nothing away, and names the call that says why.
func TestDrawingOnASharedDrawingSaysWhatIsPossible(t *testing.T) {
	for role, instead := range map[string]string{librarydomain.RoleEdit: "use comment to say what to change", librarydomain.RoleView: "artifact of your own"} {
		t.Run(role, func(t *testing.T) {
			w := newSharedDrawing(t, role)
			ask := func(id string) string {
				return w.refused(t, "open", map[string]any{"artifact": id, "edit": true, "reason": "Move quay"})
			}
			hidden := kernel.NewID("t")
			sameAsNone := func(when string) {
				change := func(id string) string {
					out := w.refused(t, "draw", map[string]any{"artifact": id, "base_version": 1, "set": []map[string]any{{"id": "a1", "x": 10}}})
					mentions(t, "draw "+when, out, `call open with "artifact": "`+id+`", "edit": true`)
					return strings.ReplaceAll(out, id, "ID")
				}
				if theirs, none := change(w.id), change(hidden); theirs != none {
					t.Errorf("draw %s tells a shared artifact from none: %s", when, theirs)
				}
			}
			sameAsNone("before it may read")
			mentions(t, "before it may read", ask(w.id), "belongs to @ana", "can't add versions", `call open with "artifact": "`+w.id+`"`)
			if list, err := w.Permission.Requests(t.Context(), w.eve); err != nil || len(list.Requests) != 0 {
				t.Errorf("asked eve for what she can't give: %+v %v", list, err)
			}
			call(t, w.mcp, "open", map[string]any{"artifact": w.id})
			w.allow(t)
			sameAsNone("when it reads it")
			mentions(t, "when it reads it", ask(w.id), "belongs to @ana", instead)
			// What eve closed to her agents reads like what nobody made.
			w.closeToAgents(t)
			if out := ask(w.id); strings.ReplaceAll(out, w.id, "ID") != strings.ReplaceAll(ask(hidden), hidden, "ID") {
				t.Errorf("asking tells a closed artifact from none: %s", out)
			}
		})
	}
}

// sharedNote is a note of ana's that eve was let into.
func (w sharedWithEve) sharedNote(t *testing.T, role string) library.PublishOutput {
	t.Helper()
	d, err := w.Library.SaveDraft(t.Context(), w.ana, library.DraftInput{Title: "Example", Body: "Shared note."})
	if err != nil {
		t.Fatal(err)
	}
	note, err := w.Library.PublishDraft(t.Context(), w.ana, library.PublishDraftInput{ID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	w.share(t, note.ArtifactID, role)
	return note
}

// can_edit is about posting versions, which a shared note never takes. What
// it takes from an agent is said beside it, and is what note-save then does.
func TestASharedNoteSaysWhetherItsTextCanBeSaved(t *testing.T) {
	for role, can := range map[string]bool{librarydomain.RoleEdit: true, librarydomain.RoleView: false} {
		t.Run(role, func(t *testing.T) {
			w := newSharedDrawing(t, role)
			note := w.sharedNote(t, role)
			call(t, w.mcp, "open", map[string]any{"artifact": note.ArtifactID})
			w.allow(t)
			out, isErr := call(t, w.mcp, "open", map[string]any{"artifact": note.ArtifactID})
			var got struct {
				Next    string
				Content struct {
					Version     int
					CanEdit     *bool `json:"can_edit"`
					CanSaveNote *bool `json:"can_save_note"`
				}
			}
			if err := json.Unmarshal([]byte(out), &got); isErr || err != nil {
				t.Fatal(out)
			}
			c := got.Content
			if c.CanSaveNote == nil || *c.CanSaveNote != can || c.CanEdit == nil || *c.CanEdit {
				t.Errorf("want can_save_note %v and no versions: %s", can, out)
			}
			if strings.Contains(got.Next, "note-save") != can {
				t.Errorf("next: %q", got.Next)
			}
			saved, isErr := call(t, w.mcp, "note-save", map[string]any{"artifact": note.ArtifactID, "base_version": c.Version, "body": "Revised"})
			if isErr == can {
				t.Errorf("it said %v, and saving: %s", can, saved)
			}
			asked, isErr := call(t, w.mcp, "open", map[string]any{"artifact": note.ArtifactID, "edit": true})
			if !isErr || strings.Contains(asked, "note-save") != can {
				t.Errorf("asking to edit: %s", asked)
			}
		})
	}
	// Any other artifact has no such field.
	w := newSharedDrawing(t, librarydomain.RoleEdit)
	call(t, w.mcp, "open", map[string]any{"artifact": w.id})
	w.allow(t)
	if out, isErr := call(t, w.mcp, "open", map[string]any{"artifact": w.id}); isErr || strings.Contains(out, "can_save_note") {
		t.Errorf("a drawing: %s", out)
	}
}
