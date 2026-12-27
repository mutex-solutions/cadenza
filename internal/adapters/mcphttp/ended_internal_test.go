package mcphttp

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

// policyRead calls after once a read has found what the session may do.
type policyRead struct {
	library.Store
	after func()
}

func (s policyRead) SessionPolicy(ctx context.Context, owner kernel.OwnerID, sessionID, artifactID string, used time.Time) (*permissiondomain.Policy, error) {
	p, err := s.Store.SessionPolicy(ctx, owner, sessionID, artifactID, used)
	s.after()
	return p, err
}

func (s policyRead) MadeBy(ctx context.Context, owner kernel.OwnerID, sessionID string, ids []string, used time.Time) (map[string]bool, bool, error) {
	made, live, err := s.Store.MadeBy(ctx, owner, sessionID, ids, used)
	s.after()
	return made, live, err
}

func (s policyRead) WaitedAnswer(ctx context.Context, owner kernel.OwnerID, questionID string, used time.Time) (*library.WaitedAnswer, error) {
	ans, err := s.Store.WaitedAnswer(ctx, owner, questionID, used)
	s.after()
	return ans, err
}

// One of a post's two questions is answered when the session ends: its wait
// says that the session ended and gives nothing, however it finds out.
func TestASessionEndedWithOneAnswerInGetsNothing(t *testing.T) {
	never := func(string) (int64, bool) { t.Error("the wait went on"); return 0, false }
	for name, wait := range map[string]func(b *backend, post, question string, afterRead *func(), revoke func()) (any, error){
		"the wait is stopped": func(b *backend, post, _ string, _ *func(), revoke func()) (any, error) {
			return b.waitPost(t.Context(), t.Context(), post, time.Now().Add(time.Hour), noPictures, func(string) (int64, bool) { revoke(); return 0, false })
		},
		"at the time-out": func(b *backend, post, _ string, afterRead *func(), revoke func()) (any, error) {
			*afterRead = revoke
			return b.waitPost(t.Context(), t.Context(), post, time.Now(), noPictures, never)
		},
		"before the next read": func(b *backend, post, _ string, _ *func(), revoke func()) (any, error) {
			return b.waitPost(t.Context(), t.Context(), post, time.Now().Add(time.Hour), noPictures, func(string) (int64, bool) { revoke(); return 0, true })
		},
		"a wait on the question": func(b *backend, _, question string, _ *func(), revoke func()) (any, error) {
			revoke()
			return b.Wait(t.Context(), question, time.Hour, noPictures)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := testkit.New(t)
			owner, _ := e.Owner(t)
			key, a := e.Session(t, e.Machine(t, "vm"), "s1")
			post, err := e.Library.Show(t.Context(), a, library.ShowInput{Title: "Plan", RetryID: "r1",
				Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}},
				Questions:   []library.PostQuestion{{Text: "One?"}, {Text: "Two?"}}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.Library.Answer(t.Context(), owner, post.QuestionIDs[0], library.AnswerInput{Text: "yes"}); err != nil {
				t.Fatal(err)
			}
			afterRead := func() {}
			lib := library.NewService(library.Deps{Store: policyRead{e.Store.Library(), func() { afterRead() }}, Files: e.Files, Templates: e.Catalog, Renderer: testkit.Markdown{},
				Clock: e.Clock, Publisher: e.Bus, Permissions: e.Permission, Sessions: e.Access, Quota: e.Accounts, BaseURL: e.BaseURL})
			b := &backend{d: Deps{Access: e.Access, Library: lib, Bus: e.Bus}, client: t.Context(), key: key,
				p: &accessdomain.Principal{Owner: owner, SessionID: a.SessionID, MachineID: a.MachineID}}
			out, err := wait(b, post.PostID, post.QuestionIDs[0], &afterRead, func() {
				if err := e.Access.RevokeSession(t.Context(), owner, a.SessionID); err != nil {
					t.Fatal(err)
				}
			})
			if !kernel.Is(err, kernel.KindUnauthorized) {
				t.Fatalf("the ended session got %+v, %v", out, err)
			}
		})
	}
}

// hangUp ends the caller as the last of many answers is marked.
type hangUp struct {
	library.Store
	left int
	end  func()
}

type hangUpTx struct {
	library.Repo
	h *hangUp
}

func (h *hangUp) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return h.Store.InTx(ctx, func(r library.Repo) error { return fn(hangUpTx{r, h}) })
}

func (x hangUpTx) MarkReplyDelivered(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) (bool, error) {
	if x.h.left--; x.h.left == 0 {
		x.h.end()
	}
	return x.Repo.MarkReplyDelivered(ctx, owner, id, at)
}

// A post can have more answers than one acknowledgement of the API names. Its
// wait still takes all of them or none.
func TestAPostsManyAnswersArePickedUpTogether(t *testing.T) {
	const first, all = 100, 201 // a post brings 100 questions at most, more are asked about it later
	ctx := t.Context()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	key, a := e.Session(t, e.Machine(t, "vm"), "s1")
	qs := make([]library.PostQuestion, first)
	for i := range qs {
		qs[i].Text = fmt.Sprintf("Question %d?", i)
	}
	post, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Plan", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}}, Questions: qs})
	if err != nil {
		t.Fatal(err)
	}
	ids := post.QuestionIDs
	for i := first; i < all; i++ {
		q, err := e.Library.Ask(ctx, a, library.AskInput{PostID: post.PostID, Text: fmt.Sprintf("Question %d?", i), RetryID: fmt.Sprintf("q%d", i)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, q.QuestionID)
	}
	var replies []string
	for _, id := range ids {
		rep, err := e.Library.Answer(ctx, owner, id, library.AnswerInput{Text: "yes"})
		if err != nil {
			t.Fatal(err)
		}
		replies = append(replies, rep.ReplyID)
	}
	listening, end := context.WithCancel(ctx)
	defer end()
	lib := library.NewService(library.Deps{Store: &hangUp{e.Store.Library(), all, end}, Files: e.Files, Templates: e.Catalog, Renderer: testkit.Markdown{},
		Clock: e.Clock, Publisher: e.Bus, Permissions: e.Permission, Sessions: e.Access, Quota: e.Accounts, BaseURL: e.BaseURL})
	b := &backend{d: Deps{Access: e.Access, Library: lib}, key: key, p: &accessdomain.Principal{Owner: owner, SessionID: a.SessionID, MachineID: a.MachineID}}
	if _, err := b.waitPost(ctx, listening, post.PostID, time.Now(), noPictures, nil); err == nil {
		t.Fatal("a wait whose caller hung up says nothing")
	}
	if err := e.Library.TakeBack(ctx, owner, replies[0]); err != nil {
		t.Fatalf("an answer the agent never got can't be taken back: %v", err)
	}
	b.d.Library = e.Library
	if _, err := b.waitPost(ctx, ctx, post.PostID, time.Now(), noPictures, nil); err != nil {
		t.Fatalf("the next wait: %v", err)
	}
	if err := e.Library.TakeBack(ctx, owner, replies[all-1]); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a returned answer is not picked up: %v", err)
	}
}
