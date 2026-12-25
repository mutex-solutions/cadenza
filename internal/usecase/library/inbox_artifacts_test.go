// An inbox read asks about the artifacts of its replies together, not one
// by one.

package library_test

import (
	"context"
	"fmt"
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
	threads, policies, lists, made int
}

func (s *perArtifactStore) MadeBy(ctx context.Context, owner kernel.OwnerID, sessionID string, ids []string, used time.Time) (map[string]bool, bool, error) {
	s.made++
	return s.Store.MadeBy(ctx, owner, sessionID, ids, used)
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

// An empty inbox looks through the machine's artifacts for what another
// session left unread only when something is left.
func TestAnEmptyInboxSearchesOnlyWhenSomethingIsLeft(t *testing.T) {
	f := setup(t)
	_, other := f.Session(t, f.mk, "session-2")
	_, err := f.Library.Show(ctx, other, library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	mustOK(t, err)
	store := &perArtifactStore{Store: f.Store.Library()}
	s := library.NewService(library.Deps{Store: store, Publisher: f.Bus, Clock: f.Clock, Sessions: f.Access, Permissions: f.Permission})
	if _, err := s.Responses(ctx, f.a); err != nil || store.lists != 0 {
		t.Fatalf("with nothing left unread the empty inbox listed the machine's artifacts %d times: %v", store.lists, err)
	}
	asked, err := f.Library.Ask(ctx, other, library.AskInput{Text: "Ship?", RetryID: "ask-1"})
	mustOK(t, err)
	_, err = f.Library.Answer(ctx, f.owner, asked.QuestionID, library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	if _, err := s.Responses(ctx, f.a); err != nil || store.lists != 1 {
		t.Fatalf("with an answer left unread: %d lists, %v", store.lists, err)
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
	state, _, err := s.QuestionState(ctx, f.a, ask.QuestionID)
	mustOK(t, err)
	if state.Answer == nil || store.policies != 0 || store.threads != 0 || store.made != 1 {
		t.Fatalf("the wait got %+v after %d policy reads, %d artifact reads and %d reads of whose it is, want 0, 0 and 1",
			state.Answer, store.policies, store.threads, store.made)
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
	apart int
}

func (n *namedOnce) Session(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, error) {
	n.apart++
	return n.Sessions.Session(ctx, owner, id)
}

func (n *namedOnce) MachineName(ctx context.Context, owner kernel.OwnerID, id string) (string, error) {
	n.apart++
	return n.Sessions.MachineName(ctx, owner, id)
}
