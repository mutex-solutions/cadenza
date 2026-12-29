package mcphttp_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// ownersNote is a note of the owner's own with one version.
func ownersNote(t *testing.T, e *testkit.Env, owner kernel.OwnerID) string {
	t.Helper()
	d, err := e.Library.SaveDraft(t.Context(), owner, library.DraftInput{Title: "Plan", Body: "first"})
	if err != nil {
		t.Fatal(err)
	}
	note, err := e.Library.PublishDraft(t.Context(), owner, library.PublishDraftInput{ID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	return note.ArtifactID
}

// An agent saves its human's own note and comments on it once it may edit it;
// before, the note is missing for both tools.
func TestToolsWriteToYourHumansOwnNote(t *testing.T) {
	e, srv, _ := setup(t)
	owner, _ := e.Owner(t)
	key, a := e.Session(t, e.Machine(t, "vm1"), "writer")
	cs := connect(t, srv.URL, key)
	id := ownersNote(t, e, owner)
	save := func(base int, body string) (string, bool) {
		return call(t, cs, "note-save", map[string]any{"artifact": id, "base_version": base, "body": body})
	}
	comment := func() (string, bool) {
		return call(t, cs, "comment", map[string]any{"artifact": id, "text": "Is this still so?"})
	}
	for tool, try := range map[string]func() (string, bool){"note-save": func() (string, bool) { return save(1, "x") }, "comment": comment} {
		if out, isErr := try(); !isErr || !strings.Contains(out, "artifact "+id+" not found") {
			t.Errorf("%s without a grant: %s", tool, out)
		}
	}
	if _, err := e.Permission.AddGrant(t.Context(), owner, permission.GrantInput{ArtifactID: id, Scope: permissiondomain.ScopeSession,
		SubjectID: a.SessionID, CanEdit: true}); err != nil {
		t.Fatal(err)
	}
	if out, isErr := call(t, cs, "open", map[string]any{"artifact": id}); isErr || !strings.Contains(out, `"can_edit":true`) {
		t.Fatalf("open: %s", out)
	}
	var saved spec.NoteSaved
	if out, isErr := save(1, "second"); isErr || json.Unmarshal([]byte(out), &saved) != nil || saved.Version != 2 {
		t.Fatalf("save: %s", out)
	}
	if out, isErr := save(1, "third"); !isErr || !strings.Contains(out, "nothing was saved") || !strings.Contains(out, `call open with "artifact": "`+id+`"`) {
		t.Errorf("a save from an old version: %s", out)
	}
	if out, isErr := comment(); isErr || !strings.Contains(out, `"reply":"r_`) {
		t.Errorf("comment: %s", out)
	}
}
