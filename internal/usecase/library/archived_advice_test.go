package library_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// adviceOf is what an error says to do.
func adviceOf(t *testing.T, err error) string {
	t.Helper()
	var e *kernel.Error
	if !errors.As(err, &e) {
		t.Fatalf("no error with a fix: %v", err)
	}
	return e.Fix
}

const startAnother = "post without --artifact"

// What the owner archived takes no version, comment or drawing change, and
// open, comment and draw say so as post does. Brought back, it takes them.
func TestAnArchivedArtifactSaysThatNothingCanBeAdded(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Plan")
	caller := library.Caller{Account: f.owner, SessionID: f.a.SessionID, MachineID: f.a.MachineID, MachineName: f.a.MachineName, Agent: f.a.Agent}
	comment := func() string {
		_, err := f.Library.Resolve(ctx, caller, id, librarydomain.RoleEdit)
		return adviceOf(t, err)
	}
	if c, err := f.Library.ReadArtifact(ctx, f.a, id, ""); err != nil || !c.CanEdit || c.Archived {
		t.Fatalf("open: %+v, %v", c, err)
	}
	if fix := comment(); !strings.Contains(fix, "cadenza post --artifact "+id) {
		t.Fatalf("comment on open work: %s", fix)
	}
	f.setStatus(t, id, librarydomain.ThreadArchived)
	_, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: id, Title: "Plan", RetryID: "again", Attachments: note("More")})
	if fix := adviceOf(t, err); !strings.Contains(fix, startAnother) {
		t.Fatalf("post: %s", fix)
	}
	c, err := f.Library.ReadArtifact(ctx, f.a, id, "")
	must(t, err)
	if c.CanEdit || !c.Archived || len(c.Posts) != 1 || c.Posts[0].MadeBy == nil {
		t.Errorf("archived: can edit %v, archived %v, posts %+v", c.CanEdit, c.Archived, c.Posts)
	}
	if fix := comment(); !strings.Contains(fix, startAnother) || strings.Contains(fix, id) {
		t.Errorf("comment on archived work: %s", fix)
	}
	f.setStatus(t, id, librarydomain.ThreadActive)
	if c, err := f.Library.ReadArtifact(ctx, f.a, id, ""); err != nil || !c.CanEdit || c.Archived {
		t.Fatalf("brought back: %+v, %v", c, err)
	}
}

// A drawing of the owner's that the session may edit: once it is archived,
// comment no longer sends the agent to draw, which refuses it too.
func TestAnArchivedDrawingIsNotOfferedToDraw(t *testing.T) {
	f := setup(t)
	scene := f.UploadAs(t, f.a, "plan.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"id":"a","type":"text","text":"Plan"}]}`))
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", NewThread: true, RetryID: "r", Attachments: []library.AttachmentInput{{File: &scene}}})
	mustOK(t, err)
	b := f.neighbour(t)
	_, err = f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: out.ThreadID, Scope: permissiondomain.ScopeSession, SubjectID: b.SessionID, CanEdit: true})
	mustOK(t, err)
	comment := func() string {
		_, err := f.Library.Resolve(ctx, library.Caller{Account: f.owner, SessionID: b.SessionID, MachineID: b.MachineID, MachineName: b.MachineName, Agent: b.Agent}, out.ThreadID, librarydomain.RoleEdit)
		return adviceOf(t, err)
	}
	if fix := comment(); !strings.Contains(fix, "cadenza draw") {
		t.Fatalf("comment on a drawing: %s", fix)
	}
	f.setStatus(t, out.ThreadID, librarydomain.ThreadArchived)
	if fix := comment(); !strings.Contains(fix, startAnother) {
		t.Errorf("comment on an archived drawing: %s", fix)
	}
	_, err = f.Library.Draw(ctx, b, out.ThreadID, library.DrawInput{BaseVersion: 1, Remove: []string{"a"}})
	if fix := adviceOf(t, err); !strings.Contains(fix, startAnother) {
		t.Errorf("draw on an archived drawing: %s", fix)
	}
}
