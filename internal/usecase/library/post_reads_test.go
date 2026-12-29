// A post does not read its whole artifact to say which questions still wait.

package library_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// wholeReads counts the reads of all of a thread's questions and posts, in
// and outside transactions.
type wholeReads struct {
	library.Store
	n *reads
}

type reads struct{ all, earlier, sessions int }

type wholeReadsRepo struct {
	library.Repo
	n *reads
}

func (s wholeReads) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error { return fn(wholeReadsRepo{r, s.n}) })
}

func (s wholeReads) ListQuestions(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Question, error) {
	s.n.all++
	return s.Store.ListQuestions(ctx, owner, threadID)
}

func (s wholeReads) ListPosts(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Post, error) {
	s.n.all++
	return s.Store.ListPosts(ctx, owner, threadID)
}

func (r wholeReadsRepo) ListQuestions(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Question, error) {
	r.n.all++
	return r.Repo.ListQuestions(ctx, owner, threadID)
}

func (r wholeReadsRepo) ListPosts(ctx context.Context, owner kernel.OwnerID, threadID string) ([]library.Post, error) {
	r.n.all++
	return r.Repo.ListPosts(ctx, owner, threadID)
}

func (r wholeReadsRepo) GetAgentSession(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, error) {
	r.n.sessions++
	return r.Repo.GetAgentSession(ctx, owner, id)
}

func (r wholeReadsRepo) OpenQuestionsBefore(ctx context.Context, owner kernel.OwnerID, threadID string, seq int) ([]library.Question, error) {
	r.n.earlier++
	return r.Repo.OpenQuestionsBefore(ctx, owner, threadID, seq)
}

func TestAPostReadsOnlyWhatStillWaitsOnEarlierVersions(t *testing.T) {
	f := setup(t)
	n := &reads{}
	s := library.NewService(library.Deps{Store: wholeReads{f.Store.Library(), n}, Files: f.Files, Templates: f.Catalog,
		Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	post := func(retry, threadID string, qs []library.PostQuestion) library.ShowOutput {
		t.Helper()
		out, err := s.Show(ctx, f.a, library.ShowInput{Title: "Plan", ThreadID: threadID, RetryID: retry,
			Attachments: []library.AttachmentInput{f.progress(t)}, Questions: qs})
		mustOK(t, err)
		return out
	}
	first := post("r1", "", nil)
	post("r2", first.ThreadID, nil)
	if n.all != 0 || n.earlier != 0 {
		t.Fatalf("posts to an artifact where nothing waits read all of it %d times and its earlier questions %d times, want 0 and 0", n.all, n.earlier)
	}
	asking := post("r3", first.ThreadID, []library.PostQuestion{{Text: "Ship?"}, {Text: "Today?"}})
	if len(asking.QuestionIDs) != 2 || len(asking.Warnings) != 0 {
		t.Fatalf("a post with two questions: %+v", asking)
	}
	next := post("r4", first.ThreadID, nil)
	if len(next.Warnings) != 1 || !strings.HasPrefix(next.Warnings[0], "2 open questions on earlier versions still wait") {
		t.Fatalf("warnings %q", next.Warnings)
	}
	if n.all != 0 || n.earlier != 1 {
		t.Fatalf("with questions waiting: %d reads of the whole artifact and %d of its earlier questions, want 0 and 1", n.all, n.earlier)
	}
}

// An answer to the session that made the artifact does not look up where
// that session is: the artifact says it.
func TestAnAnswerToTheMakerDoesNotLookUpItsMachine(t *testing.T) {
	f := setup(t)
	n := &reads{}
	s := library.NewService(library.Deps{Store: wholeReads{f.Store.Library(), n}, Files: f.Files, Templates: f.Catalog,
		Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	asked, err := s.Ask(ctx, f.a, library.AskInput{Text: "Ship?", RetryID: "ask-1"})
	mustOK(t, err)
	n.sessions = 0
	out, err := s.Answer(ctx, f.owner, asked.QuestionID, library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	if n.sessions != 0 || out.ReplyID == "" {
		t.Fatalf("the answer read the maker's session %d times in its transaction, want 0", n.sessions)
	}
}

// What a notification says of a post, and what the agent hears when it sends
// the post again, come from that post and what still waits before it.
func TestAPostIsDescribedAndRepeatedWithoutReadingTheWholeArtifact(t *testing.T) {
	f := setup(t)
	n := &reads{}
	s := f.libraryOn(wholeReads{f.Store.Library(), n})
	in := library.ShowInput{Title: "Plan", RetryID: "r1", Attachments: []library.AttachmentInput{f.progress(t)}, Questions: manyQuestions(3)}
	first, err := s.Show(ctx, f.a, in)
	mustOK(t, err)
	in = library.ShowInput{Title: "Plan", ThreadID: first.ThreadID, RetryID: "r2", Attachments: []library.AttachmentInput{f.progress(t)}, Questions: manyQuestions(2)}
	second, err := s.Show(ctx, f.a, in)
	mustOK(t, err)
	n.all = 0
	info, err := s.Describe(ctx, eventlogdomain.Event{Owner: f.owner, Kind: eventlogdomain.EventPostAdded, ThreadID: first.ThreadID, RefID: second.PostID})
	mustOK(t, err)
	if !info.Asks || info.Questions != 2 {
		t.Errorf("a post with two questions is described as %+v", info)
	}
	if n.all != 0 {
		t.Errorf("describing a post read all of its artifact %d times", n.all)
	}
	n.all = 0
	again, err := s.Show(ctx, f.a, in)
	mustOK(t, err)
	if again.PostID != second.PostID || !slices.Equal(again.QuestionIDs, second.QuestionIDs) || !slices.Equal(again.Warnings, second.Warnings) || len(again.Warnings) != 2 {
		t.Errorf("sent again: %+v, want %+v", again, second)
	}
	if n.all != 0 {
		t.Errorf("a post sent again read all of its artifact %d times", n.all)
	}
}
