package library_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// The account's choice "Agents may edit": only their own work, or each
// other's work too.

func (f *together) agentsEdit(t *testing.T, choice permissiondomain.AgentsEdit) {
	t.Helper()
	_, err := f.Permission.SetAgentsEdit(ctx, f.owner, string(choice))
	mustOK(t, err)
}

// decide is a asking to edit and the owner answering with decision.
func (f *together) decide(t *testing.T, a library.Actor, decision string) {
	t.Helper()
	req, err := f.Library.RequestAccess(ctx, a, f.art, "", true)
	if err != nil || req.Status != permissiondomain.OpenWaiting {
		t.Fatalf("asking to edit: %+v, %v", req, err)
	}
	mustOK(t, f.Permission.DecideRequest(ctx, f.owner, req.RequestID, decision))
}

func (f *together) editorsBy(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, e := range f.access(t).Editors {
		out[e.SessionID] = e.By
	}
	return out
}

// With "Each other's work too" a session that can read an agent's artifact
// edits it without asking, by the same rules as any editor: it names the
// version it started from, and the artifact stays its maker's.
func TestAgentsEditEachOthersWork(t *testing.T) {
	f := setupTogether(t)
	_, near := f.Session(t, f.mk, "session-2") // reads at the default level: same computer
	if _, err := f.post(near, "two", 1); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("only their own work: %v", err)
	}
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	if c, err := f.Library.ReadArtifact(ctx, near, f.art, ""); err != nil || !c.CanEdit {
		t.Fatalf("it reads that it can edit: %+v, %v", c, err)
	}
	if req, err := f.Library.RequestAccess(ctx, near, f.art, "", true); err != nil || req.Status != permissiondomain.OpenEditable || req.RequestID != "" {
		t.Fatalf("asking to edit needs no answer: %+v, %v", req, err)
	}
	if _, err := f.post(near, "two", 0); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a version made without opening the latest: %v", err)
	}
	out, err := f.post(near, "two", 1)
	if err != nil || out.Version != 2 {
		t.Fatalf("its version: %+v, %v", out, err)
	}
	v := f.thread(t, f.art)
	eq(t, "who made version 2", v.Posts[1].MadeBy.SessionID, near.SessionID)
	acc := f.access(t)
	eq(t, "the maker", acc.Maker.SessionID, f.a.SessionID)
	eq(t, "who can edit", f.editorsBy(t), map[string]string{f.a.SessionID: library.EditorMaker, near.SessionID: permissiondomain.EditSetting})
	// A session on another computer can't read it at this level, so the
	// choice gives it nothing.
	if _, err := f.post(f.ed, "three", 2); err == nil || kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a session that can't read it: %v", err)
	}
	// Back to "Only their own work": refused at once.
	f.agentsEdit(t, permissiondomain.AgentsEditOwn)
	if _, err := f.post(near, "three", 2); !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "--edit") {
		t.Fatalf("after the owner chose own work again: %v", err)
	}
	if f.versions(t) != 2 {
		t.Fatal("a refused post was stored")
	}
	eq(t, "who can edit now", f.editorsBy(t), map[string]string{f.a.SessionID: library.EditorMaker})
}

// The same agent's next session, after /clear, is one of "each other": with
// the choice on it continues its earlier work without asking.
func TestEachOtherCoversAnAgentsNextSession(t *testing.T) {
	f := setupTogether(t)
	_, next := f.Session(t, f.mk, "session-2")
	f.Clock.Advance(24 * time.Hour)
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	if out, err := f.post(next, "two", 1); err != nil || out.Version != 2 {
		t.Fatalf("the next session: %+v, %v", out, err)
	}
	eq(t, "the maker", f.access(t).Maker.SessionID, f.a.SessionID)
}

// The owner's own canvas always needs Allow editing, whatever the choice.
func TestEachOtherLeavesTheOwnersCanvas(t *testing.T) {
	f, _ := canvasWith(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	if c, err := f.Library.ReadArtifact(ctx, f.a, f.art, ""); err != nil || c.CanEdit {
		t.Fatalf("a session that reads the canvas: %+v, %v", c, err)
	}
	_, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Notes", ThreadID: f.art, RetryID: "mine", BaseVersion: 1, Attachments: note("mine")})
	if !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("a version on the owner's canvas without Allow editing: %v", err)
	}
	if req, err := f.Library.RequestAccess(ctx, f.a, f.art, "", true); err != nil || req.Status != permissiondomain.OpenWaiting {
		t.Fatalf("it has to ask: %+v, %v", req, err)
	}
	eq(t, "who can edit the canvas", f.editorsBy(t), map[string]string{f.ed.SessionID: permissiondomain.EditGrant})
}

// The owner's View only, Don't allow and Can view beat the choice, and Can
// edit beats an earlier no.
func TestTheOwnersNoBeatsEachOther(t *testing.T) {
	for name, refuse := range map[string]func(t *testing.T, f *together, a library.Actor){
		"View only": func(t *testing.T, f *together, a library.Actor) {
			f.decide(t, a, permissiondomain.DecisionAllowSession)
		},
		"Don't allow": func(t *testing.T, f *together, a library.Actor) { f.decide(t, a, permissiondomain.DecisionDeny) },
		"Can view": func(t *testing.T, f *together, a library.Actor) {
			_, err := f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: f.art, Scope: permissiondomain.ScopeSession, SubjectID: a.SessionID})
			mustOK(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setupTogether(t)
			_, near := f.Session(t, f.mk, "session-2")
			_, other := f.Session(t, f.mk, "session-3")
			refuse(t, f, near)
			f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
			if c, err := f.Library.ReadArtifact(ctx, near, f.art, ""); err != nil || c.CanEdit {
				t.Fatalf("it still reads, and can't edit: %+v, %v", c, err)
			}
			if _, err := f.post(near, "two", 1); !kernel.Is(err, kernel.KindForbidden) {
				t.Fatalf("its post: %v", err)
			}
			eq(t, "who can edit", f.editorsBy(t), map[string]string{f.a.SessionID: library.EditorMaker, other.SessionID: permissiondomain.EditSetting})
			// A change of the level is no change of mind about this artifact.
			f.setLevel(t, permissiondomain.LevelAllAgents)
			if _, err := f.post(near, "two", 1); !kernel.Is(err, kernel.KindForbidden) {
				t.Fatalf("its post after a change of the level: %v", err)
			}
			// Can edit, given by the owner, is the later word.
			_, err := f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: f.art, Scope: permissiondomain.ScopeSession,
				SubjectID: near.SessionID, CanEdit: true})
			mustOK(t, err)
			if out, err := f.post(near, "two", 1); err != nil || out.Version != 2 {
				t.Fatalf("after Can edit: %+v, %v", out, err)
			}
		})
	}
}

// An answer can go to a session that edits by the choice, and stops going
// there when the owner chooses own work again.
func TestAnAnswerForASessionThatEditsByTheChoice(t *testing.T) {
	f := setupTogether(t)
	_, near := f.Session(t, f.mk, "session-2")
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	q, err := f.Library.Ask(ctx, near, library.AskInput{ThreadID: f.art, Text: "Round?", RetryID: "q"})
	mustOK(t, err)
	mine, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, Text: "Blue?", RetryID: "q2"})
	mustOK(t, err)
	chosen, err := f.Library.Answer(ctx, f.owner, mine.QuestionID, library.AnswerInput{Text: "blue", SessionID: near.SessionID})
	if err != nil || chosen.To.SessionID != near.SessionID {
		t.Fatalf("the owner chose a session that edits by the choice: %+v, %v", chosen.To, err)
	}
	f.agentsEdit(t, permissiondomain.AgentsEditOwn)
	if _, err := f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Text: "round"}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("an answer for a session that can't edit any more: %v", err)
	}
	for _, asked := range f.thread(t, f.art).Questions {
		if asked.ID == q.QuestionID && asked.Status != librarydomain.QuestionOpen {
			t.Fatalf("the refused answer changed the question: %+v", asked)
		}
	}
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	sent, err := f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Text: "round"})
	if err != nil || sent.To.SessionID != near.SessionID {
		t.Fatalf("with the choice on again: %+v, %v", sent.To, err)
	}
}

// A new session that the owner lets edit its agent's earlier work names the
// version it opened: nothing its agent made before counts as seen.
func TestANewSessionHasSeenNothing(t *testing.T) {
	f := setupTogether(t)
	_, next := f.Session(t, f.mk, "session-2")
	f.allowEdit(t, next)
	if _, err := f.post(next, "two", 0); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "cadenza open") {
		t.Fatalf("a post without a base: %v", err)
	}
	if out, err := f.post(next, "two", 1); err != nil || out.Version != 2 {
		t.Fatalf("made from the version it opened: %+v, %v", out, err)
	}
	// The maker did not see version 2: an older CLI, which names no base,
	// is refused until it opened it.
	if _, err := f.post(f.a, "three", 0); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("the maker over a version it has not seen: %v", err)
	}
	if out, err := f.post(f.a, "three", 2); err != nil || out.Version != 3 {
		t.Fatalf("the maker, from version 2: %+v, %v", out, err)
	}
}

// A session whose key was not used for as long as a key lives is gone: an
// answer for it is refused and nothing is stored, whether it made the
// artifact or the owner let it edit; the owner can't choose it either, and
// chooses a session that is there.
func TestAnAnswerForASessionNotUsedAnyMore(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	byMaker, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, Text: "Blue?", RetryID: "q1"})
	mustOK(t, err)
	byEditor, err := f.Library.Ask(ctx, f.ed, library.AskInput{ThreadID: f.art, Text: "Round?", RetryID: "q2"})
	mustOK(t, err)
	f.Clock.Advance(accessdomain.SessionKeyIdleTTL)
	for name, id := range map[string]string{"the maker": byMaker.QuestionID, "the editor": byEditor.QuestionID} {
		if _, err := f.Library.Answer(ctx, f.owner, id, library.AnswerInput{Text: "yes"}); !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("an answer for %s, whose session is not used any more: %v", name, err)
		}
	}
	if _, err := f.Library.Answer(ctx, f.owner, byMaker.QuestionID, library.AnswerInput{Text: "yes", SessionID: f.ed.SessionID}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("choosing a session that is not used any more: %v", err)
	}
	for _, q := range f.thread(t, f.art).Questions {
		if q.Status != librarydomain.QuestionOpen {
			t.Fatalf("a refused answer changed the question: %+v", q)
		}
	}
	if got := f.replies(t); len(got) != 0 {
		t.Fatalf("stored for a session that is gone: %+v", got)
	}
	_, next := f.Session(t, f.mk, "session-2")
	f.allowEdit(t, next)
	sent, err := f.Library.Answer(ctx, f.owner, byMaker.QuestionID, library.AnswerInput{Text: "yes", SessionID: next.SessionID})
	if err != nil || sent.To.SessionID != next.SessionID {
		t.Fatalf("the owner chose a session that is there: %+v, %v", sent.To, err)
	}
}
