package library_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// More of "Agents may edit": requests that wait, refusals, who is listed.

// A session that waits for an answer to its request to edit hears that it may
// when the owner chooses each other's work.
func TestAWaitHearsTheChoice(t *testing.T) {
	f := setupTogether(t)
	_, next := f.Session(t, f.mk, "after-clear")
	r, err := f.Library.RequestAccess(ctx, next, f.art, "please", true)
	mustOK(t, err)
	eq(t, "before", r.Status, permissiondomain.OpenWaiting)
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	got, err := f.Library.AccessRequestState(ctx, next, r.RequestID)
	mustOK(t, err)
	eq(t, "after", got.Status, permissiondomain.OpenEditable)
	f.agentsEdit(t, permissiondomain.AgentsEditOwn)
	if _, err := f.post(next, "two", 1); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("its post after the owner chose own work again: %v", err)
	}
}

// A refusal says how to ask to edit, also when the session can't even read
// the artifact, and never says that it can.
func TestARefusedPostSaysHowToAskAtLevelOne(t *testing.T) {
	f := setupTogether(t)
	f.setLevel(t, permissiondomain.LevelOwnWork)
	_, next := f.Session(t, f.mk, "after-clear")
	_, err := f.post(next, "next", 1)
	said := fmt.Sprint(err)
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(said, "cadenza open "+f.art+" --edit") || strings.Contains(said, "you can read it") {
		t.Fatalf("the refusal: %v", err)
	}
}

// The refusal is true for the owner's canvas and for a question the session
// asked itself, before the owner took editing away.
func TestARefusalSaysWhoseItIs(t *testing.T) {
	f := setupTogether(t)
	_, near := f.Session(t, f.mk, "session-2")
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	q, err := f.Library.Ask(ctx, near, library.AskInput{ThreadID: f.art, Text: "Round?", RetryID: "q"})
	mustOK(t, err)
	f.agentsEdit(t, permissiondomain.AgentsEditOwn)
	_, _, err = f.Library.QuestionState(ctx, near, q.QuestionID)
	if want := "question " + q.QuestionID + " is in artifact " + f.art + ", which was made in another agent session"; !strings.Contains(fmt.Sprint(err), want) {
		t.Fatalf("waiting for its own question: %v, want %q", err, want)
	}
	c, _ := canvasWith(t)
	c.setLevel(t, permissiondomain.LevelEverything)
	_, err = c.Library.Show(ctx, c.a, library.ShowInput{Title: "Notes", ThreadID: c.art, RetryID: "mine", BaseVersion: 1, Attachments: note("mine")})
	if said := fmt.Sprint(err); !strings.Contains(said, "is your human's canvas; you can read it") || !strings.Contains(said, "--edit") {
		t.Fatalf("a version on the canvas: %v", err)
	}
}

// Every session that can edit is listed, however many there are: the apps
// take one that is missing for one that can't edit any more.
func TestEveryEditorIsListed(t *testing.T) {
	f := setupTogether(t)
	_, first := f.Session(t, f.mk, "first")
	f.allowEdit(t, first)
	q, err := f.Library.Ask(ctx, first, library.AskInput{ThreadID: f.art, Text: "Continue?", RetryID: "q"})
	mustOK(t, err)
	f.Clock.Advance(time.Minute)
	const later = 60
	for i := range later {
		f.Session(t, f.mk, fmt.Sprintf("later-%d", i))
	}
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	for _, g := range f.access(t).Grants {
		if g.SubjectID == first.SessionID {
			mustOK(t, f.Permission.RemoveGrant(ctx, f.owner, g.ID))
		}
	}
	list := f.editorsBy(t)
	eq(t, "how many are listed", len(list), later+2)
	eq(t, "the one that asked", list[first.SessionID], permissiondomain.EditSetting)
	for _, e := range f.access(t).Editors {
		if e.Agent == "" || e.Machine == "" {
			t.Fatalf("listed without its names: %+v", e)
		}
	}
	sent, err := f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	eq(t, "who gets the answer", sent.To.SessionID, first.SessionID)
}

// A library upload the owner attaches to an answer opens for the session that
// asked, on the other computer.
func TestTheAskerOpensAnAttachedUpload(t *testing.T) {
	f := setupTogether(t)
	f.setLevel(t, permissiondomain.LevelAllAgents)
	f.agentsEdit(t, permissiondomain.AgentsEditEachOther)
	up := f.upload(t, "Guide", "brand")
	q, err := f.Library.Ask(ctx, f.ed, library.AskInput{ThreadID: f.art, Text: "Which?", RetryID: "q"})
	mustOK(t, err)
	sent, err := f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Text: "guide", Artifacts: []string{up.ArtifactID}})
	mustOK(t, err)
	eq(t, "who gets the answer", sent.To.SessionID, f.ed.SessionID)
	if _, err := f.Library.ReadArtifact(ctx, f.ed, up.ArtifactID, ""); err != nil {
		t.Errorf("the one that asked can't open the attached upload: %v", err)
	}
}

// A version says that the session that made it is gone.
func TestAVersionSaysItsMakerIsGone(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	_, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	gone := func() []bool {
		t.Helper()
		v := f.thread(t, f.art)
		return []bool{v.Posts[0].MadeBy.Ended, v.Posts[1].MadeBy.Ended}
	}
	eq(t, "both are there", gone(), []bool{false, false})
	mustOK(t, f.Access.RevokeSession(ctx, f.owner, f.ed.SessionID))
	eq(t, "the editor ended", gone(), []bool{false, true})
}

// A library row names the agent that waits: the one whose review it is, else
// the one that asked first.
func TestALibraryRowNamesWhoAsks(t *testing.T) {
	f := setupTogether(t)
	m, err := f.Access.Authenticate(ctx, f.mk)
	mustOK(t, err)
	key, err := f.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "codex", AgentSessionID: "session-c"})
	mustOK(t, err)
	who, err := f.Access.Authenticate(ctx, key.SessionKey)
	mustOK(t, err)
	codex := library.Actor{Owner: who.Owner, SessionID: who.SessionID, MachineID: who.MachineID, MachineName: who.MachineName, Agent: who.Agent}
	f.allowEdit(t, codex)
	row := func() library.Item {
		t.Helper()
		for _, it := range f.page(t, library.Query{}).Items {
			if it.ID == f.art {
				return it
			}
		}
		t.Fatal("no row")
		return library.Item{}
	}
	eq(t, "nobody asks", row().AskedBy, "")
	_, err = f.post(codex, "two", 1)
	mustOK(t, err)
	_, err = f.Library.Ask(ctx, codex, library.AskInput{ThreadID: f.art, Text: "Round?", RetryID: "q"})
	mustOK(t, err)
	eq(t, "the editor asks", []any{row().AskedBy, row().WantsOK}, []any{"codex", false})
	f.Clock.Advance(time.Minute)
	_, err = f.post(f.a, "three", 2)
	mustOK(t, err)
	three := f.thread(t, f.art).Posts[2].ID
	_, err = f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: f.art, PostID: three, Review: true, Text: "Ready?", RetryID: "rv"})
	mustOK(t, err)
	eq(t, "the maker's review comes first", []any{row().AskedBy, row().WantsOK}, []any{"claude-code", true})
}
