// An inbox read asks about the artifacts of its replies together, not one
// by one.

package library_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type perArtifactStore struct {
	library.Store
	threads, policies, lists, made, undelivered, left, replies, questions, picked, answers int
}

func (s *perArtifactStore) MadeBy(ctx context.Context, owner kernel.OwnerID, sessionID string, ids []string, used time.Time) (map[string]bool, bool, error) {
	s.made++
	return s.Store.MadeBy(ctx, owner, sessionID, ids, used)
}

func (s *perArtifactStore) WaitedAnswer(ctx context.Context, owner kernel.OwnerID, questionID string, used time.Time) (*library.WaitedAnswer, error) {
	s.answers++
	return s.Store.WaitedAnswer(ctx, owner, questionID, used)
}

func (s *perArtifactStore) AnswerFor(ctx context.Context, owner kernel.OwnerID, questionID string) (*library.Reply, error) {
	s.answers++
	return s.Store.AnswerFor(ctx, owner, questionID)
}

func (s *perArtifactStore) AnswerBefore(ctx context.Context, rep *library.Reply) (*library.Reply, error) {
	s.answers++
	return s.Store.AnswerBefore(ctx, rep)
}

func (s *perArtifactStore) Undelivered(ctx context.Context, owner kernel.OwnerID, sessionID string, after int64, limit int) ([]library.Reply, error) {
	s.undelivered++
	return s.Store.Undelivered(ctx, owner, sessionID, after, limit)
}

func (s *perArtifactStore) LeftUnread(ctx context.Context, a library.Actor, sessions int) (library.LeftUnread, error) {
	s.left++
	return s.Store.LeftUnread(ctx, a, sessions)
}

func (s *perArtifactStore) ListReplies(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Reply, error) {
	s.replies++
	return s.Store.ListReplies(ctx, owner, threadID)
}

func (s *perArtifactStore) ListQuestions(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Question, error) {
	s.questions++
	return s.Store.ListQuestions(ctx, owner, threadID)
}

func (s *perArtifactStore) PickedUp(ctx context.Context, owner kernel.OwnerID, threadID, before string, limit int) ([]library.PickedUp, error) {
	s.picked++
	return s.Store.PickedUp(ctx, owner, threadID, before, limit)
}

func (s *perArtifactStore) ListThreads(ctx context.Context, owner kernel.OwnerID, machineID string, archived bool, limit int) ([]library.ThreadRow, error) {
	s.lists++
	return s.Store.ListThreads(ctx, owner, machineID, archived, limit)
}

func (s *perArtifactStore) GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	s.threads++
	return s.Store.GetThread(ctx, owner, id)
}

func (s *perArtifactStore) SessionPolicy(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string, used time.Time) (*permissiondomain.Policy, error) {
	s.policies++
	return s.Store.SessionPolicy(ctx, owner, sessionID, artifactID, used)
}

func TestInboxReadsDoNotGrowWithItsArtifacts(t *testing.T) {
	f := setup(t)
	for i := range 6 {
		ask, err := f.Library.Ask(ctx, f.a, library.AskInput{NewThread: true, Title: fmt.Sprint("Task ", i), Text: "Go on?", RetryID: fmt.Sprint("q", i)})
		mustOK(t, err)
		_, err = f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Text: "yes"})
		mustOK(t, err)
	}
	store := &perArtifactStore{Store: f.Store.Library()}
	s := library.NewService(library.Deps{Store: store, Publisher: f.Bus, Clock: f.Clock})
	got, err := s.Responses(ctx, f.a)
	mustOK(t, err)
	if len(got.Items) != 6 {
		t.Fatalf("%d answers in the inbox, want 6", len(got.Items))
	}
	if store.threads != 0 || store.policies != 0 || store.made != 1 {
		t.Fatalf("six artifacts of the session's own cost %d artifact reads, %d policy reads and %d reads of whose they are, want 0, 0 and 1",
			store.threads, store.policies, store.made)
	}
}

// An empty inbox beside many earlier sessions with unread answers finds them
// with one read of the artifacts and one of who asked again: it reads no
// session and no session's replies on its own.
func TestAnEmptyInboxBesideManySessionsReadsThemTogether(t *testing.T) {
	f := setup(t)
	for i := range 12 {
		_, earlier := f.Session(t, f.mk, fmt.Sprint("earlier-", i))
		asked, err := f.Library.Ask(ctx, earlier, library.AskInput{NewThread: true, Title: fmt.Sprint("Task ", i), Text: "Ship?", Why: "The release is ready",
			IfYes: "I ship", IfNo: "I wait", RetryID: fmt.Sprint("ask-", i)})
		mustOK(t, err)
		_, err = f.Library.Answer(ctx, f.owner, asked.QuestionID, library.AnswerInput{Text: "yes"})
		mustOK(t, err)
	}
	store := &perArtifactStore{Store: f.Store.Library()}
	named := namedOnce{Sessions: f.Access}
	s := library.NewService(library.Deps{Store: store, Publisher: f.Bus, Clock: f.Clock, Sessions: &named, Permissions: f.Permission})
	got, err := s.Responses(ctx, f.a)
	mustOK(t, err)
	if len(got.Items) != 0 || !strings.Contains(got.NextStep, "Another session of yours has not read") {
		t.Fatalf("the empty inbox says %q with %d items", got.NextStep, len(got.Items))
	}
	if store.lists != 0 || store.undelivered != 1 || store.left != 1 || named.apart != 0 {
		t.Fatalf("beside 12 sessions: %d lists of artifacts, %d reads of unread replies, %d of what is left, %d of single sessions; want 0, 1, 1, 0",
			store.lists, store.undelivered, store.left, named.apart)
	}
}

// The session that made an artifact gets what is sent there while it lives:
// an answer for it and its wait read no policy and no artifact for that.
func TestTheMakersAnswerAndWaitReadNoPolicy(t *testing.T) {
	f := setup(t)
	store := &perArtifactStore{Store: f.Store.Library()}
	named := namedOnce{Sessions: f.Access}
	s := library.NewService(library.Deps{Store: txCounted{store, store}, Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: &named, Quota: f.Accounts, BaseURL: f.BaseURL})
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{NewThread: true, Title: "Task", Text: "Go on?", RetryID: "q"})
	mustOK(t, err)
	out, err := s.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	if out.To == nil || out.To.SessionID != f.a.SessionID || out.To.Machine != "vm-03" || store.policies != 0 || named.apart != 0 {
		t.Fatalf("the answer went to %+v after %d policy reads and %d reads of the session or its machine alone, want the maker on vm-03, 0 and 0",
			out.To, store.policies, named.apart)
	}
	store.answers = 0
	state, _, err := s.QuestionState(ctx, f.a, ask.QuestionID)
	mustOK(t, err)
	if state.Answer == nil || store.policies != 0 || store.threads != 0 || store.made != 0 || store.answers != 1 {
		t.Fatalf("the wait got %+v after %d policy reads, %d artifact reads, %d reads of whose it is and %d of answers, want 0, 0, 0 and 1",
			state.Answer, store.policies, store.threads, store.made, store.answers)
	}
}

// A session the owner lets edit, waiting on its own question, is asked about
// once: what it may do is read, not also whether it made the artifact. The
// maker reads a correction's earlier answer without looking for one before it.
func TestAnEditorsWaitReadsOnceWhatItMayDo(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	q := f.edAsks(t)
	_, err := f.Library.Answer(ctx, f.owner, q, library.AnswerInput{Text: "round"})
	mustOK(t, err)
	f.pickUp(t, f.ed)
	_, err = f.Library.Answer(ctx, f.owner, q, library.AnswerInput{Text: "square", Again: true})
	mustOK(t, err)
	store := &perArtifactStore{Store: f.Store.Library()}
	s := library.NewService(library.Deps{Store: store, Publisher: f.Bus, Clock: f.Clock, Files: f.Files, Sessions: f.Access, Permissions: f.Permission})
	st, _, err := s.QuestionState(ctx, f.ed, q)
	mustOK(t, err)
	if st.Answer == nil || st.Answer.Text != "square" || !st.Answer.Correction {
		t.Fatalf("the editor's answer: %+v", st.Answer)
	}
	if store.made != 0 || store.threads != 1 || store.policies != 1 || store.answers != 1 {
		t.Fatalf("the editor's wait: %d reads of whose it is, %d of the artifact, %d policies, %d answers; want 0, 1, 1, 1",
			store.made, store.threads, store.policies, store.answers)
	}
	store.answers = 0
	st, _, err = s.QuestionState(ctx, f.a, q)
	mustOK(t, err)
	if st.Answer == nil || st.Answer.Text != "round" || st.Answer.Correction || store.answers != 2 {
		t.Fatalf("the maker reads %+v with %d reads of answers, want the first answer and 2", st.Answer, store.answers)
	}
}

// txCounted counts the policy reads in transactions too.
type txCounted struct {
	library.Store
	n *perArtifactStore
}

type txCountedRepo struct {
	library.Repo
	n *perArtifactStore
}

func (s txCounted) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.n.InTx(ctx, func(r library.Repo) error { return fn(txCountedRepo{r, s.n}) })
}

func (r txCountedRepo) SessionPolicy(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string, used time.Time) (*permissiondomain.Policy, error) {
	r.n.policies++
	return r.Repo.SessionPolicy(ctx, owner, sessionID, artifactID, used)
}

// namedOnce counts the reads of a session or of a machine's name on its own.
type namedOnce struct {
	library.Sessions
	apart, named int
}

func (n *namedOnce) SessionNamed(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, string, error) {
	n.named++
	return n.Sessions.SessionNamed(ctx, owner, id)
}

func (n *namedOnce) Session(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, error) {
	n.apart++
	return n.Sessions.Session(ctx, owner, id)
}

func (n *namedOnce) MachineName(ctx context.Context, owner kernel.OwnerID, id string) (string, error) {
	n.apart++
	return n.Sessions.MachineName(ctx, owner, id)
}

// An agent that reads its artifact gets the owner's answers it picked up from
// one read, with the question and whom each was for; the owner's access panel
// names the maker without reading the artifact a second time.
func TestAnArtifactsDecisionsAndItsAccessPanelReadOnce(t *testing.T) {
	f := setup(t)
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{NewThread: true, Title: "Task", Text: "Go on?", Why: "It is ready", IfYes: "I go on", IfNo: "I stop", RetryID: "q"})
	mustOK(t, err)
	_, err = f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	resp, err := f.Library.Responses(ctx, f.a)
	mustOK(t, err)
	mustOK(t, f.Library.Ack(ctx, f.a, resp.Cursor))
	store := &perArtifactStore{Store: f.Store.Library()}
	named := namedOnce{Sessions: f.Access}
	s := library.NewService(library.Deps{Store: store, Publisher: f.Bus, Clock: f.Clock, Sessions: &named, Permissions: f.Permission})
	c, err := s.ReadArtifact(ctx, f.a, ask.ThreadID, "")
	mustOK(t, err)
	if len(c.Decisions) != 1 || c.Decisions[0].Question != "Go on?" || c.Decisions[0].Text != "yes" || c.Decisions[0].ForMachine != "vm-03" || !c.Decisions[0].Mine {
		t.Fatalf("decisions: %+v", c.Decisions)
	}
	if store.picked != 1 || store.replies != 0 || store.questions != 0 || named.apart != 0 {
		t.Fatalf("the decisions cost %d reads of what was picked up, %d of all replies, %d of all questions and %d of single sessions; want 1, 0, 0, 0",
			store.picked, store.replies, store.questions, named.apart)
	}
	acc, err := s.ArtifactAccess(ctx, f.owner, ask.ThreadID)
	mustOK(t, err)
	if acc.Maker == nil || acc.Maker.SessionID != f.a.SessionID || acc.Maker.Machine != "vm-03" || len(acc.Editors) != 1 || store.threads != 0 {
		t.Fatalf("the access panel: maker %+v, %d editors, %d more reads of the artifact, want the maker, 1 and 0", acc.Maker, len(acc.Editors), store.threads)
	}
	testThePanelDoesNotReadTheMakerAgain(t, f, s, &named, acc, ask.ThreadID)
}

func testThePanelDoesNotReadTheMakerAgain(t *testing.T, f *fixture, lib *library.Service, named *namedOnce, acc library.ArtifactAccess, thread string) {
	t.Helper()
	// With "Each other's work too" the live sessions are read for who can
	// edit: the maker is one of them and is not read again.
	_, err := f.Permission.SetAgentsEdit(ctx, f.owner, string(permissiondomain.AgentsEditEachOther))
	mustOK(t, err)
	named.named = 0
	again, err := lib.ArtifactAccess(ctx, f.owner, thread)
	mustOK(t, err)
	if again.Maker == nil || *again.Maker != *acc.Maker || len(again.Editors) != 1 || again.Editors[0] != acc.Editors[0] || named.named != 0 || named.apart != 0 {
		t.Fatalf("with the live sessions read: maker %+v (before %+v), editors %+v, %d reads of the maker's session; want the same and 0",
			again.Maker, acc.Maker, again.Editors, named.named+named.apart)
	}
}
