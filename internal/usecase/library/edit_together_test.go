package library_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Several agents adding versions to one artifact: who may, the base a
// version names, and who gets what the owner sends.

func note(body string) []library.AttachmentInput {
	data, _ := json.Marshal(map[string]string{"body": body})
	return []library.AttachmentInput{{Template: library.NoteTemplate, Data: data}}
}

// together is the maker's artifact at version 1 and ed, a session on
// another computer.
type together struct {
	*fixture
	art string
	ed  library.Actor
}

func setupTogether(t *testing.T) *together {
	t.Helper()
	f := setup(t)
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "v1", Attachments: note("one")})
	mustOK(t, err)
	_, ed := f.Session(t, f.Machine(t, "macbook"), "session-e")
	return &together{fixture: f, art: show.ThreadID, ed: ed}
}

// allowEdit is a asking to edit and the owner allowing it.
func (f *together) allowEdit(t *testing.T, a library.Actor) {
	t.Helper()
	req, err := f.Library.RequestAccess(ctx, a, f.art, "to add my part", true)
	if err != nil || req.Status != permissiondomain.OpenWaiting {
		t.Fatalf("asking to edit: %+v, %v", req, err)
	}
	mustOK(t, f.Permission.DecideRequest(ctx, f.owner, req.RequestID, permissiondomain.DecisionAllowEdit))
}

func (f *together) post(a library.Actor, retry string, base int) (library.ShowOutput, error) {
	return f.Library.Show(ctx, a, library.ShowInput{Title: "Plan", ThreadID: f.art, RetryID: retry, BaseVersion: base, Attachments: note(retry)})
}

func (f *together) versions(t *testing.T) int {
	t.Helper()
	v, err := f.Library.ThreadView(ctx, f.owner, f.art)
	mustOK(t, err)
	return len(v.Posts)
}

// pickUp reads a's inbox and acknowledges it, and returns the reply ids.
func (f *together) pickUp(t *testing.T, a library.Actor) []string {
	t.Helper()
	resp, err := f.Library.Responses(ctx, a)
	mustOK(t, err)
	ids := make([]string, 0, len(resp.Items))
	for _, it := range resp.Items {
		ids = append(ids, it.ID)
	}
	mustOK(t, f.Library.Acknowledge(ctx, a, library.AckInput{Cursor: resp.Cursor, ReplyIDs: ids}))
	return ids
}

// Reading is not writing: a session with a grant to read, and one that reads
// at its level, can't post, ask or finish there, and is told how to ask.
func TestAReaderCannotAddAVersion(t *testing.T) {
	f := setupTogether(t)
	_, err := f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: f.art, Scope: permissiondomain.ScopeSession, SubjectID: f.ed.SessionID})
	mustOK(t, err)
	_, near := f.Session(t, f.mk, "session-2")
	for name, a := range map[string]library.Actor{"with a grant to read": f.ed, "on the maker's computer": near} {
		if c, err := f.Library.ReadArtifact(ctx, a, f.art); err != nil || c.CanEdit || c.Decisions != nil {
			t.Fatalf("%s: reads %+v, %v", name, c, err)
		}
		_, err := f.post(a, "mine", 1)
		if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "--edit") {
			t.Fatalf("%s: post: %v", name, err)
		}
		if _, err := f.Library.Ask(ctx, a, library.AskInput{ThreadID: f.art, Text: "May I?", RetryID: "q"}); !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("%s: ask: %v", name, err)
		}
		if _, err := f.Library.Done(ctx, a, f.art, ""); !kernel.Is(err, kernel.KindForbidden) {
			t.Fatalf("%s: done: %v", name, err)
		}
	}
	if f.versions(t) != 1 {
		t.Fatal("a reader added a version")
	}
}

// A session the owner lets edit adds a version made from the latest one. The
// artifact stays its maker's, and so does what the owner sent the maker.
func TestAnEditorAddsAVersion(t *testing.T) {
	f := setupTogether(t)
	_, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: f.firstPost(t), Kind: librarydomain.ReplyNote, Text: "for the maker"})
	mustOK(t, err)
	f.allowEdit(t, f.ed)
	c, err := f.Library.ReadArtifact(ctx, f.ed, f.art)
	mustOK(t, err)
	eq(t, "the editor reads", []any{c.CanEdit, c.Version}, []any{true, 1})
	out, err := f.post(f.ed, "two", c.Version)
	mustOK(t, err)
	eq(t, "the editor's version", []any{out.Version, out.ThreadID}, []any{2, f.art})
	v, err := f.Library.ThreadView(ctx, f.owner, f.art)
	mustOK(t, err)
	eq(t, "the artifact stays its maker's", []any{v.Thread.Machine, len(v.Posts)}, []any{"vm-03", 2})
	first, second := v.Posts[0].MadeBy, v.Posts[1].MadeBy
	if first == nil || second == nil || second.Agent == "" {
		t.Fatalf("made by %+v and %+v", first, second)
	}
	eq(t, "version 1 made by", []any{first.Machine, first.SessionID, first.Kind}, []any{"vm-03", f.a.SessionID, permissiondomain.AuthorAgent})
	eq(t, "version 2 made by", []any{second.Machine, second.SessionID, v.Posts[1].BaseVersion}, []any{"macbook", f.ed.SessionID, 1})
	eq(t, "the editor's inbox", len(f.pickUp(t, f.ed)), 0)
	eq(t, "the maker's inbox", len(f.pickUp(t, f.a)), 1)
	// The same post again is the same version, not a third.
	again, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	eq(t, "a retry", []any{again.PostID, f.versions(t)}, []any{out.PostID, 2})
}

func (f *together) firstPost(t *testing.T) string {
	t.Helper()
	v, err := f.Library.ThreadView(ctx, f.owner, f.art)
	mustOK(t, err)
	return v.Posts[0].ID
}

// A version made without seeing the one somebody else added is refused and
// nothing is stored, for the editor and for the maker alike.
func TestAStaleBaseIsRefused(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	_, err := f.post(f.ed, "blind", 0)
	wantKind(t, "an editor that never opened it", err, kernel.KindConflict, "you have not opened it")
	_, err = f.post(f.ed, "future", 5)
	wantKind(t, "a base that doesn't exist", err, kernel.KindInvalid, "")
	f.wantVersion(t, "the editor from version 1", f.ed, 1, 2)

	// The maker with an older CLI names no base: it has not seen version 2.
	_, err = f.post(f.a, "three", 0)
	wantKind(t, "the maker over an unseen version", err, kernel.KindConflict, "macbook")
	var ke *kernel.Error
	if !errors.As(err, &ke) || ke.ArtifactID != f.art {
		t.Fatalf("the refusal does not name the artifact: %v", err)
	}
	_, err = f.post(f.a, "three", 1)
	wantKind(t, "the maker from version 1", err, kernel.KindConflict, "")
	eq(t, "versions after refused posts", f.versions(t), 2)
	f.wantVersion(t, "the maker from version 2", f.a, 2, 3)
	_, err = f.post(f.ed, "four", 2)
	wantKind(t, "the editor from version 2", err, kernel.KindConflict, "")
	f.wantVersion(t, "the editor from version 3", f.ed, 3, 4)
	// Nobody else posted since its own version: no base is needed.
	f.wantVersion(t, "the editor after its own version", f.ed, 0, 5)
	// A base is checked exactly: text made from an older version is not the
	// latest because its session posted since.
	for name, who := range map[string]library.Actor{"the editor": f.ed, "the maker": f.a} {
		_, err := f.post(who, "old", 3)
		wantKind(t, name+" from a version before the latest", err, kernel.KindConflict, "")
	}
	eq(t, "versions after refused posts", f.versions(t), 5)
}

// wantVersion posts from base as a and fails unless that is version want.
func (f *together) wantVersion(t *testing.T, what string, a library.Actor, base, want int) {
	t.Helper()
	out, err := f.post(a, what, base)
	if err != nil || out.Version != want {
		t.Fatalf("%s: %+v, %v", what, out, err)
	}
}

// eq fails unless got is want.
func eq(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %+v, want %+v", what, got, want)
	}
}

// wantKind fails unless err is of kind and its text has part.
func wantKind(t *testing.T, what string, err error, kind kernel.Kind, part string) {
	t.Helper()
	if !kernel.Is(err, kind) || !strings.Contains(err.Error(), part) {
		t.Fatalf("%s: %v", what, err)
	}
}

// Without another writer nothing changes for a maker that names no base.
func TestTheMakerAloneNeedsNoBase(t *testing.T) {
	f := setupTogether(t)
	for _, retry := range []string{"two", "three"} {
		if _, err := f.post(f.a, retry, 0); err != nil {
			t.Fatalf("%s: %v", retry, err)
		}
	}
	// A question in its own artifact names none either, also after another
	// agent's version.
	f.allowEdit(t, f.ed)
	_, err := f.post(f.ed, "four", 3)
	mustOK(t, err)
	if _, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, Text: "Which one?", RetryID: "q1"}); err != nil {
		t.Fatalf("a question after another agent's version: %v", err)
	}
}

// Removing access, or switching to Can view, stops the session's next post.
func TestEditingRemovedAtOnce(t *testing.T) {
	for name, take := range map[string]func(f *together, grant string) error{
		"removed": func(f *together, grant string) error { return f.Permission.RemoveGrant(ctx, f.owner, grant) },
		"can view": func(f *together, grant string) error {
			return f.Permission.SetGrantEdit(ctx, f.owner, grant, permission.GrantEditInput{})
		},
	} {
		f := setupTogether(t)
		f.allowEdit(t, f.ed)
		_, err := f.post(f.ed, "two", 1)
		mustOK(t, err)
		grants, err := f.Permission.Grants(ctx, f.owner)
		if err != nil || len(grants.Grants) != 1 || !grants.Grants[0].CanEdit {
			t.Fatalf("%s: grants %+v, %v", name, grants, err)
		}
		mustOK(t, take(f, grants.Grants[0].ID))
		if _, err := f.post(f.ed, "three", 2); !kernel.Is(err, kernel.KindForbidden) && !kernel.Is(err, kernel.KindNotFound) {
			t.Fatalf("%s: the next post: %v", name, err)
		}
		if _, err := f.Library.Done(ctx, f.ed, f.art, ""); err == nil {
			t.Fatalf("%s: done still works", name)
		}
		if f.versions(t) != 2 {
			t.Fatalf("%s: a version was added after", name)
		}
	}
}

// stalePermissions answers with the policy as it was when it was first
// read: a post that read it before the owner removed the session.
type stalePermissions struct {
	*permission.Service
	was *permissiondomain.Policy
}

func (s *stalePermissions) Policy(ctx context.Context, v permissiondomain.Viewer, id string) (*permissiondomain.Policy, error) {
	if s.was != nil {
		return s.was, nil
	}
	p, err := s.Service.Policy(ctx, v, id)
	s.was = p
	return p, err
}

// A post that read the grant before the owner removed it is refused when it
// writes: the grant is checked again under the artifact's lock.
func TestRemovedWhileAPostIsOnItsWay(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	perms := &stalePermissions{Service: f.Permission}
	if _, err := perms.Policy(ctx, permissiondomain.Viewer{Owner: f.ed.Owner, MachineID: f.ed.MachineID, SessionID: f.ed.SessionID}, f.art); err != nil {
		t.Fatal(err)
	}
	grants, _ := f.Permission.Grants(ctx, f.owner)
	mustOK(t, f.Permission.RemoveGrant(ctx, f.owner, grants.Grants[0].ID))
	lib := library.NewService(library.Deps{Store: f.Store.Library(), Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: perms, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	_, err := lib.Show(ctx, f.ed, library.ShowInput{Title: "Plan", ThreadID: f.art, RetryID: "late", BaseVersion: 1, Attachments: note("late")})
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "took editing") {
		t.Fatalf("a post that raced the removal: %v", err)
	}
	if f.versions(t) != 1 {
		t.Fatal("the post was stored")
	}
}

// After /clear the maker's new session carries on as before, and the new
// session of an agent that was let to edit has to ask again.
func TestAfterClearAskAgain(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	_, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	edMachine := f.Machine(t, "macbook-2")
	_, first := f.Session(t, edMachine, "session-x")
	f.allowEdit(t, first)
	_, err = f.post(first, "three", 2)
	mustOK(t, err)
	_, next := f.Session(t, edMachine, "session-y")
	_, makerNext := f.Session(t, f.mk, "session-2")
	f.Clock.Advance(library.AdoptAfterIdle)

	if _, err := f.post(next, "four", 3); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("an editor's new session: %v", err)
	}
	if c, err := f.Library.RequestAccess(ctx, next, f.art, "", true); err != nil || c.Status != permissiondomain.OpenWaiting {
		t.Fatalf("it asks again: %+v, %v", c, err)
	}
	// The maker's new session names no base (an older CLI): it has to see
	// the editors' versions first, then it carries on and holds the artifact.
	if _, err := f.post(makerNext, "four", 0); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("the maker's new session over unseen versions: %v", err)
	}
	if out, err := f.post(makerNext, "four", 3); err != nil || out.Version != 4 {
		t.Fatalf("the maker's new session: %+v, %v", out, err)
	}
	if c, err := f.Library.ReadArtifact(ctx, makerNext, f.art); err != nil || !c.CanEdit {
		t.Fatalf("it holds the artifact: %+v, %v", c, err)
	}
	// The editors keep editing: the artifact changing hands took nothing.
	if out, err := f.post(f.ed, "five", 4); err != nil || out.Version != 5 {
		t.Fatalf("the editor after the maker's /clear: %+v, %v", out, err)
	}
}

// An upload is nobody's to edit.
func TestAnUploadIsNotEdited(t *testing.T) {
	f := setupTogether(t)
	up, err := f.Library.Upload(ctx, f.owner, library.UploadArtifactInput{Title: "Brief",
		Files: []media.FileRef{f.Upload("brief.pdf", "application/pdf", []byte("%PDF-1.4 brief"))}})
	mustOK(t, err)
	if _, err := f.Library.RequestAccess(ctx, f.a, up.ArtifactID, "", true); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("asking to edit an upload: %v", err)
	}
}

// The session's list of what it can write to has what the owner lets it
// edit, once, and loses it when the owner takes editing away.
func TestEditableWorkIsListed(t *testing.T) {
	f := setupTogether(t)
	_, near := f.Session(t, f.mk, "session-2")
	listed := func(a library.Actor) int {
		t.Helper()
		list, err := f.Library.AgentThreads(ctx, a)
		mustOK(t, err)
		n := 0
		for _, th := range list.Threads {
			if th.ID == f.art {
				n++
			}
		}
		return n
	}
	if listed(f.ed) != 0 || listed(near) != 0 {
		t.Fatal("a reader's list has the artifact")
	}
	f.allowEdit(t, f.ed)
	f.allowEdit(t, near)
	f.Clock.Advance(library.AdoptAfterIdle) // near could also take it over: still listed once
	if listed(f.ed) != 1 || listed(near) != 1 || listed(f.a) != 1 {
		t.Fatalf("listed %d, %d and %d times, want once each", listed(f.ed), listed(near), listed(f.a))
	}
	grants, _ := f.Permission.Grants(ctx, f.owner)
	for _, g := range grants.Grants {
		if g.SubjectID == f.ed.SessionID {
			mustOK(t, f.Permission.RemoveGrant(ctx, f.owner, g.ID))
		}
	}
	if listed(f.ed) != 0 {
		t.Fatal("still listed after Remove")
	}
}

// A new version by another agent closes the review of the version before:
// the agent waiting on it hears that it was replaced.
func TestAnEditorsVersionClosesTheReview(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	review, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, PostID: f.firstPost(t), Text: "Approve this?", Review: true, RetryID: "rv"})
	mustOK(t, err)
	plain, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, Text: "Blue?", RetryID: "q"})
	mustOK(t, err)
	two, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	st, _, err := f.Library.QuestionState(ctx, f.a, review.QuestionID)
	if err != nil || st.Status != librarydomain.QuestionReplaced || st.ReplacedBy != two.PostID {
		t.Fatalf("the review after another agent's version: %+v, %v", st, err)
	}
	if st, _, err := f.Library.QuestionState(ctx, f.a, plain.QuestionID); err != nil || st.Status != librarydomain.QuestionOpen {
		t.Fatalf("a plain question stays open: %+v, %v", st, err)
	}
}
