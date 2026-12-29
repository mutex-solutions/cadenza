package library_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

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
		if c, err := f.Library.ReadArtifact(ctx, a, f.art, ""); err != nil || c.CanEdit || c.Decisions != nil {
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
	c, err := f.Library.ReadArtifact(ctx, f.ed, f.art, "")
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

func TestStaleBaseNamesTheMakerOnOneLine(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	f.ed.Agent = "A\n" + strings.Repeat("a", 90)
	f.ed.MachineName = "M\r\n" + strings.Repeat("m", 90)
	f.wantVersion(t, "the editor from version 1", f.ed, 1, 2)
	_, err := f.post(f.a, "three", 1)
	want := "A " + strings.Repeat("a", 77) + "… on M " + strings.Repeat("m", 77) + "…;"
	wantKind(t, "the maker from version 1", err, kernel.KindConflict, want)
}

// A version made without seeing the one somebody else added is refused and
// nothing is stored, for the editor and for the maker alike.
func TestAStaleBaseIsRefused(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	_, err := f.post(f.ed, "blind", 0)
	wantKind(t, "an editor that never opened it", err, kernel.KindConflict, "your post doesn't name a version it builds on")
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
	if !strings.Contains(ke.Fix, "(CLI 0.3.5 or newer; `cadenza upgrade` updates an older one)") {
		t.Fatalf("an older CLI is not told that it needs an upgrade: %q", ke.Fix)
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
	// Versions 4 and 5 are the editor's: to the maker they came after its base.
	_, err = f.post(f.a, "old", 3)
	wantKind(t, "the maker from a version before the editor's", err, kernel.KindConflict, "")
	eq(t, "versions after refused posts", f.versions(t), 5)
}

// A session has seen what it made itself: its own versions after the base
// don't refuse a post, so several sent at the same moment are all kept.
func TestOwnVersionsAfterTheBasePass(t *testing.T) {
	f := setupTogether(t)
	for i, name := range []string{"two", "three", "four", "five"} {
		f.wantVersion(t, "the maker's "+name+" from version 1", f.a, 1, i+2)
	}
	f.allowEdit(t, f.ed)
	f.wantVersion(t, "the editor from version 5", f.ed, 5, 6)
	f.wantVersion(t, "the editor from version 5 again", f.ed, 5, 7)
	f.wantVersion(t, "the editor from its own version 6", f.ed, 6, 8)
}

// Somebody else's version after the base still refuses, also with the
// session's own versions around it: the maker's, the owner's on a canvas,
// and one of the same agent's next session.
func TestAnotherVersionBetweenOwnOnesIsRefused(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	f.wantVersion(t, "the editor from version 1", f.ed, 1, 2)
	f.wantVersion(t, "the maker from version 2", f.a, 2, 3)
	f.wantVersion(t, "the editor from version 3", f.ed, 3, 4)
	for _, base := range []int{1, 2} {
		_, err := f.post(f.ed, "old", base)
		wantKind(t, "the editor from before the maker's version", err, kernel.KindConflict, "vm-03")
	}
	_, err := f.post(f.a, "old", 2)
	wantKind(t, "the maker from before the editor's version 4", err, kernel.KindConflict, "macbook")
	eq(t, "versions after refused posts", f.versions(t), 4)
	f.wantVersion(t, "the editor from the maker's version", f.ed, 3, 5)

	// The same agent in its next session is somebody else.
	_, next := f.Session(t, f.mk, "session-2")
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	f.wantVersion(t, "the next session from version 5", next, 5, 6)
	f.wantVersion(t, "the next session from version 5 again", next, 5, 7)
	_, err = f.post(f.a, "old", 3)
	wantKind(t, "the maker over its agent's next session", err, kernel.KindConflict, "")
	_, err = f.post(f.ed, "old", 5)
	wantKind(t, "the editor over the next session's versions", err, kernel.KindConflict, "")
	eq(t, "versions at the end", f.versions(t), 7)
}

// The same on the owner's canvas an agent may edit.
func TestOwnVersionsOnACanvas(t *testing.T) {
	f, _ := canvasWith(t)
	f.wantVersion(t, "the agent from version 1", f.ed, 1, 2)
	f.wantVersion(t, "the agent from version 1 again", f.ed, 1, 3)
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: f.art, Title: "Notes", Body: "the owner again", BaseVersion: 3})
	mustOK(t, err)
	pub, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID, BaseVersion: 3})
	mustOK(t, err)
	eq(t, "the owner's version", pub.Version, 4)
	f.wantVersion(t, "the agent from the owner's version", f.ed, 4, 5)
	for _, base := range []int{1, 3} {
		_, err = f.post(f.ed, "old", base)
		wantKind(t, "the agent from before the owner's version", err, kernel.KindConflict, "your human")
	}
	f.wantVersion(t, "the agent from the owner's version again", f.ed, 4, 6)
	eq(t, "versions at the end", f.versions(t), 6)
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

func (s *stalePermissions) Policy(ctx context.Context, v permissiondomain.Viewer, ids ...string) (*permissiondomain.Policy, error) {
	if s.was != nil {
		return s.was, nil
	}
	p, err := s.Service.Policy(ctx, v, ids...)
	s.was = p
	return p, err
}

func (f *together) afterRemoval(t *testing.T) *library.Service {
	t.Helper()
	perms := &stalePermissions{Service: f.Permission}
	if _, err := perms.Policy(ctx, permissiondomain.Viewer{Owner: f.ed.Owner, MachineID: f.ed.MachineID, SessionID: f.ed.SessionID}, f.art); err != nil {
		t.Fatal(err)
	}
	grants, _ := f.Permission.Grants(ctx, f.owner)
	mustOK(t, f.Permission.RemoveGrant(ctx, f.owner, grants.Grants[0].ID))
	return library.NewService(library.Deps{Store: f.Store.Library(), Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: perms, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
}

func TestReplyUsesCurrentEditingPermission(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	comment, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: f.firstPost(t), Kind: librarydomain.ReplyNote, Text: "Please check"})
	mustOK(t, err)
	if err := f.afterRemoval(t).AgentReply(ctx, f.ed, comment.ReplyID, "Checked"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("reply without editing: %v", err)
	}
}

func TestArchiveUsesCurrentReadPermission(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	_, err := f.Library.SetAgentsArchiveOthers(ctx, f.owner, true)
	mustOK(t, err)
	if err := f.afterRemoval(t).Archive(ctx, f.ed, f.art); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("archive without reading: %v", err)
	}
}

// A post that read the grant before the owner removed it is refused when it
// writes: the grant is checked again under the artifact's lock.
func TestRemovedWhileAPostIsOnItsWay(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	lib := f.afterRemoval(t)
	_, err := lib.Show(ctx, f.ed, library.ShowInput{Title: "Plan", ThreadID: f.art, RetryID: "late", BaseVersion: 1, Attachments: note("late")})
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "took editing") {
		t.Fatalf("a post that raced the removal: %v", err)
	}
	if f.versions(t) != 1 {
		t.Fatal("the post was stored")
	}
}

// A new session has to ask, whoever it is: the new session of an agent that
// was let to edit, and the maker's own next session on the same computer.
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
	f.Clock.Advance(24 * time.Hour)

	for name, a := range map[string]library.Actor{"an editor's new session": next, "the maker's new session": makerNext} {
		for _, base := range []int{0, 3} {
			if _, err := f.post(a, "four", base); !kernel.Is(err, kernel.KindForbidden) {
				t.Fatalf("%s, base %d: %v", name, base, err)
			}
		}
	}
	if c, err := f.Library.RequestAccess(ctx, next, f.art, "", true); err != nil || c.Status != permissiondomain.OpenWaiting {
		t.Fatalf("it asks again: %+v, %v", c, err)
	}
	if c, err := f.Library.ReadArtifact(ctx, makerNext, f.art, ""); err != nil || c.CanEdit {
		t.Fatalf("the maker's new session reads it and can't edit: %+v, %v", c, err)
	}
	if f.versions(t) != 3 {
		t.Fatal("a refused post was stored")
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

// A version the owner put back is somebody else's, also between the
// session's own.
func TestAPutBackVersionBetweenOwnOnesIsRefused(t *testing.T) {
	f := setupTogether(t)
	f.wantVersion(t, "the maker from version 1", f.a, 1, 2)
	back, err := f.Library.PutBack(ctx, f.owner, f.art, library.PutBackInput{Version: 1, BaseVersion: 2})
	mustOK(t, err)
	eq(t, "put back as", back.Version, 3)
	_, err = f.post(f.a, "blind", 2)
	wantKind(t, "the maker over the version put back", err, kernel.KindConflict, "your human")
	f.wantVersion(t, "the maker from the version put back", f.a, 3, 4)
	_, err = f.post(f.a, "old", 2)
	wantKind(t, "the maker from before it, with its own after", err, kernel.KindConflict, "version 3 was added by your human")
	f.wantVersion(t, "the maker from the version put back, again", f.a, 3, 5)
}
