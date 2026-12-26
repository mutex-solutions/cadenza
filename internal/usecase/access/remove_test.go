package access_test

import (
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// removeFixture is one owner with an author machine, a reader machine to
// remove, another machine that stays, their grants, rules and request.
type removeFixture struct {
	e        *testkit.Env
	owner    kernel.OwnerID
	reader   library.Actor
	other    library.Actor
	oneID    string
	twoID    string
	before   int64
	viewer   permissiondomain.Viewer
	artifact permissiondomain.Artifact
}

// Removing a machine ends what it and its sessions were given, in the same
// transaction, with an event each: the grants to the machine and to its
// sessions go, its sessions' open requests close and artifact rules naming
// it clear. Another machine's grants and rules stay, and the removed
// machine's sessions can't ask again.
func TestRemoveMachineEndsItsAccess(t *testing.T) {
	f := setupRemoveMachine(t)
	if err := f.e.Access.RemoveMachine(ctx, f.owner, f.reader.MachineID); err != nil {
		t.Fatal(err)
	}
	checkMachineAccessEnded(t, f)
	if _, err := f.e.Permission.Request(ctx, f.viewer, f.artifact, "again", false); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("a removed machine's session asked: %v", err)
	}
	if err := f.e.Access.RemoveMachine(ctx, f.owner, f.reader.MachineID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("removing twice: %v", err)
	}
}

// Removing a machine revokes its sessions, and only its; their keys still
// say the machine was removed, not that the person revoked the session.
func TestRemoveMachineRevokesItsSessions(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	key, gone := e.Session(t, e.Machine(t, "vm-gone"), "one")
	otherKey, other := e.Session(t, e.Machine(t, "vm-stays"), "two")
	if err := e.Access.RemoveMachine(ctx, owner, gone.MachineID); err != nil {
		t.Fatal(err)
	}
	if as, err := e.Access.Session(ctx, owner, gone.SessionID); err != nil || as.RevokedAt == nil {
		t.Fatalf("the removed machine's session: %+v %v", as, err)
	}
	if as, err := e.Access.Session(ctx, owner, other.SessionID); err != nil || as.RevokedAt != nil {
		t.Fatalf("the other machine's session: %+v %v", as, err)
	}
	if _, err := e.Access.Authenticate(ctx, otherKey); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.Authenticate(ctx, key); !kernel.Is(err, kernel.KindUnauthorized) || !strings.Contains(err.Error(), "machine was removed") {
		t.Fatalf("the removed machine's session key: %v", err)
	}
}

// Removing a machine whose rule restricted an artifact must not widen it to
// the level: other machines still need a request.
func TestRemoveMachineRuleBecomesOwnerOnly(t *testing.T) {
	f := setupRemoveMachine(t)
	if _, err := f.e.Permission.SetLevel(ctx, f.owner, permissiondomain.LevelAllAgents); err != nil {
		t.Fatal(err)
	}
	_, other := f.e.Session(t, f.e.Machine(t, "vm-viewer"), "viewer")
	viewer := permissiondomain.Viewer{Owner: f.owner, MachineID: other.MachineID, SessionID: other.SessionID}
	artifact := permissiondomain.Artifact{ID: f.oneID, Owner: f.owner, Author: permissiondomain.AuthorAgent}
	before, err := f.e.Permission.Policy(ctx, viewer, f.oneID)
	if err != nil {
		t.Fatal(err)
	}
	if before.Decide(artifact) != permissiondomain.Ask {
		t.Fatalf("before removal other machine: %s, want ask", before.Decide(artifact))
	}
	if err := f.e.Access.RemoveMachine(ctx, f.owner, f.reader.MachineID); err != nil {
		t.Fatal(err)
	}
	after, err := f.e.Permission.Policy(ctx, viewer, f.oneID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Decide(artifact) != permissiondomain.Ask {
		t.Fatalf("after removal other machine: %s, want ask", after.Decide(artifact))
	}
}

func setupRemoveMachine(t *testing.T) *removeFixture {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	_, reader := e.Session(t, e.Machine(t, "macbook"), "reader")
	_, other := e.Session(t, e.Machine(t, "vm1"), "other")
	ref := e.UploadAs(t, author, "a.html", media.TypeHTML, []byte("<p>a"))
	one, _ := e.Library.Show(ctx, author, library.ShowInput{Title: "one", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	two, _ := e.Library.Show(ctx, author, library.ShowInput{Title: "two", NewThread: true, RetryID: "r2", Attachments: []library.AttachmentInput{{File: &ref}}})
	for _, g := range []permission.GrantInput{
		{ArtifactID: one.ThreadID, Scope: permissiondomain.ScopeSession, SubjectID: reader.SessionID},
		{ArtifactID: one.ThreadID, Scope: permissiondomain.ScopeMachine, SubjectID: reader.MachineID},
		{ArtifactID: one.ThreadID, Scope: permissiondomain.ScopeMachine, SubjectID: other.MachineID},
	} {
		if _, err := e.Permission.AddGrant(ctx, owner, g); err != nil {
			t.Fatal(err)
		}
	}
	f := &removeFixture{e: e, owner: owner, reader: reader, other: other, oneID: one.ThreadID, twoID: two.ThreadID,
		viewer: permissiondomain.Viewer{Owner: owner, MachineID: reader.MachineID, SessionID: reader.SessionID},
		artifact: permissiondomain.Artifact{ID: two.ThreadID, Owner: owner, Author: permissiondomain.AuthorAgent,
			MachineID: author.MachineID, SessionID: author.SessionID}}
	if out, err := e.Permission.Request(ctx, f.viewer, f.artifact, "need it", false); err != nil || out.Status != permissiondomain.OpenWaiting {
		t.Fatalf("request: %+v %v", out, err)
	}
	setMachineRule(t, e, owner, one.ThreadID, reader.MachineID)
	setMachineRule(t, e, owner, two.ThreadID, other.MachineID)
	f.before, _ = e.Store.Events().LatestSeq(ctx, owner)
	return f
}

func setMachineRule(t *testing.T, e *testkit.Env, owner kernel.OwnerID, artifactID, machineID string) {
	t.Helper()
	in := permission.ArtifactAccessInput{Rule: permissiondomain.RuleMachine, MachineID: machineID}
	if err := e.Permission.SetArtifactAccess(ctx, owner, artifactID, in); err != nil {
		t.Fatal(err)
	}
}

func checkMachineAccessEnded(t *testing.T, f *removeFixture) {
	t.Helper()
	if gs, _ := f.e.Permission.Grants(ctx, f.owner); len(gs.Grants) != 1 || gs.Grants[0].SubjectID != f.other.MachineID {
		t.Fatalf("only another machine's grant stays: %+v", gs.Grants)
	}
	if rs, _ := f.e.Permission.Requests(ctx, f.owner); len(rs.Requests) != 0 {
		t.Fatalf("a removed machine's requests close: %+v", rs.Requests)
	}
	if acc, _ := f.e.Permission.ArtifactAccess(ctx, f.owner, f.oneID); acc.Rule != permissiondomain.RuleOwnerOnly || acc.MachineID != "" {
		t.Fatalf("the removed machine's rule must become owner-only: %+v", acc)
	}
	if acc, _ := f.e.Permission.ArtifactAccess(ctx, f.owner, f.twoID); acc.Rule != permissiondomain.RuleMachine || acc.MachineID != f.other.MachineID {
		t.Fatalf("another machine's rule changed: %+v", acc)
	}
	checkRemovalEventCounts(t, f)
}

func checkRemovalEventCounts(t *testing.T, f *removeFixture) {
	t.Helper()
	evs, _ := f.e.Store.Events().ListEvents(ctx, f.owner, f.before, 10)
	counts := map[string]int{}
	for _, ev := range evs {
		counts[ev.Kind]++
	}
	if counts[eventlogdomain.EventAccessRevoked] != 2 || counts[eventlogdomain.EventAccessDecided] != 1 ||
		counts[eventlogdomain.EventAccessChanged] != 1 || counts[eventlogdomain.EventMachineChanged] != 1 {
		t.Fatalf("events %+v", evs)
	}
}

// A removed machine's open questions close without an answer: nobody could
// pick one up. Another machine's question stays open.
func TestRemoveMachineClosesItsQuestions(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, gone := e.Session(t, e.Machine(t, "macbook"), "gone")
	_, stays := e.Session(t, e.Machine(t, "vm1"), "stays")
	ask := func(a library.Actor) library.AskOutput {
		t.Helper()
		out, err := e.Library.Ask(ctx, a, library.AskInput{Text: "Ship it?", RetryID: "q1"})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	closed, open := ask(gone), ask(stays)
	before, _ := e.Store.Events().LatestSeq(ctx, owner)
	if err := e.Access.RemoveMachine(ctx, owner, gone.MachineID); err != nil {
		t.Fatal(err)
	}
	checkClosedUnanswered(t, e, owner, closed)
	if q, err := e.Store.Library().GetQuestion(ctx, owner, open.QuestionID); err != nil || !q.Open() {
		t.Fatalf("another machine's question closed: %+v %v", q, err)
	}
	evs, _ := e.Store.Events().ListEvents(ctx, owner, before, 10)
	if len(evs) != 2 || evs[0].Kind != eventlogdomain.EventQuestionChanged || evs[0].RefID != closed.QuestionID || evs[0].ThreadID != closed.ThreadID {
		t.Fatalf("events %+v", evs)
	}
}

// Each question a removed machine leaves unanswered is closed in the trace of
// its artifact, by the owner who removed the machine, with its number.
func TestQuestionsClosedWithAMachineAreInTheTrace(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, gone := e.Session(t, e.Machine(t, "macbook"), "gone")
	ref := e.UploadAs(t, gone, "a.html", media.TypeHTML, []byte("<p>a"))
	out, err := e.Library.Show(ctx, gone, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}},
		Questions: []library.PostQuestion{{Text: "Ship it?"}, {Text: "Tell the team?"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Access.RemoveMachine(ctx, owner, gone.MachineID); err != nil {
		t.Fatal(err)
	}
	lines, err := e.Store.Sharing().ListTrace(ctx, owner, out.ThreadID, math.MaxInt64, 10)
	if err != nil {
		t.Fatal(err)
	}
	asked, closed := map[string]int{}, map[string]int{}
	for _, l := range lines {
		switch l.Action {
		case librarydomain.TraceAsked:
			asked[l.SubjectID] = l.QuestionNo
		case librarydomain.TraceDismissed:
			closed[l.SubjectID] = l.QuestionNo
			if l.By != librarydomain.ByPerson(owner) || l.SubjectKind != librarydomain.SubjectQuestion {
				t.Errorf("closed by or about the wrong one: %+v", l)
			}
		}
	}
	if len(asked) != 2 || !maps.Equal(asked, closed) || slices.Max(slices.Collect(maps.Values(closed))) != 2 {
		t.Errorf("asked %v, closed in the trace %v", asked, closed)
	}
}

// checkClosedUnanswered checks that the question asked is closed, has no
// answer, takes none, and no longer counts on its artifact.
func checkClosedUnanswered(t *testing.T, e *testkit.Env, owner kernel.OwnerID, asked library.AskOutput) {
	t.Helper()
	if q, err := e.Store.Library().GetQuestion(ctx, owner, asked.QuestionID); err != nil || q.Status != librarydomain.QuestionDismissed || q.ClosedAt == nil {
		t.Fatalf("the removed machine's question: %+v %v", q, err)
	}
	if _, err := e.Store.Library().AnswerFor(ctx, owner, asked.QuestionID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("closing must not answer: %v", err)
	}
	if th, err := e.Store.Library().GetThread(ctx, owner, asked.ThreadID); err != nil || th.OpenQuestions != 0 {
		t.Fatalf("its artifact still counts a question: %+v %v", th, err)
	}
	if _, err := e.Library.Answer(ctx, owner, asked.QuestionID, library.AnswerInput{Text: "yes"}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("answering a closed question: %v", err)
	}
}
