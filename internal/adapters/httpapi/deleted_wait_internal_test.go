package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// readHook runs once, after a read of an artifact, and counts the reads of a
// post's questions.
type readHook struct {
	library.Store
	after func()
	posts atomic.Int32
}

func (s *readHook) ListPostQuestions(ctx context.Context, owner kernel.OwnerID, postID string) ([]library.Question, error) {
	s.posts.Add(1)
	return s.Store.ListPostQuestions(ctx, owner, postID)
}

func (s *readHook) GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	t, err := s.Store.GetThread(ctx, owner, id)
	if run := s.after; run != nil {
		s.after = nil
		run()
	}
	return t, err
}

// deletedWait is a post with an open question, and the API its agent waits on.
type deletedWait struct {
	*testkit.Env
	a     *API
	store *readHook
	key   string
	p     *accessdomain.Principal
	post  library.ShowOutput
}

func newDeletedWait(t *testing.T) *deletedWait {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	key, agent := e.Session(t, e.Machine(t, "vm"), "s1")
	post, err := e.Library.Show(t.Context(), agent, library.ShowInput{Title: "Plan", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}}, Questions: []library.PostQuestion{{Text: "One?"}, {Text: "Two?"}}})
	h := &deletedWait{Env: e, store: &readHook{Store: e.Store.Library()}, key: key, post: post,
		p: &accessdomain.Principal{Role: accessdomain.RoleSession, Owner: owner, SessionID: agent.SessionID, MachineID: agent.MachineID, Agent: agent.Agent}}
	h.must(t, err)
	h.must(t, e.Library.Dismiss(t.Context(), owner, post.QuestionIDs[1]))
	h.a = New(Deps{Access: e.Access, Bus: e.Bus, Clock: e.Clock, Library: library.NewService(library.Deps{Store: h.store, Files: e.Files, Templates: e.Catalog,
		Renderer: testkit.Markdown{}, Clock: e.Clock, Publisher: e.Bus, Permissions: e.Permission, Sessions: e.Access, Quota: e.Accounts, BaseURL: e.BaseURL})})
	return h
}

func (h *deletedWait) must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Error(err)
	}
}

// on is a wait of 20 seconds on the open question, or on the post.
func (h *deletedWait) on(t *testing.T, what string) (handler, *httptest.ResponseRecorder, *http.Request) {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?timeout=20", nil)
	r.Header.Set("Authorization", "Bearer "+h.key)
	if what == "post" {
		r.SetPathValue("id", h.post.PostID)
		return h.a.postAnswers, httptest.NewRecorder(), r
	}
	r.SetPathValue("id", h.post.QuestionIDs[0])
	return h.a.wait, httptest.NewRecorder(), r
}

// remove deletes the artifact, with more events than a wait keeps if missed.
func (h *deletedWait) remove(t *testing.T, missed bool) {
	h.must(t, h.Library.Delete(t.Context(), h.p.Owner, h.post.ThreadID))
	for i := 0; missed && i < 70; i++ {
		_, err := h.Permission.SetLevel(t.Context(), h.p.Owner, permissiondomain.LevelOwnWork+i%2)
		h.must(t, err)
	}
}

// A held wait that reads the state while the artifact is deleted, because
// something else happened or it missed events, goes on until the owner can
// hardly undo the delete. Then, or at its timeout, it says so.
func TestAHeldWaitOutlastsADelete(t *testing.T) {
	const timeout, undone = 20 * time.Second, 5 * time.Second
	for _, on := range []string{"question", "post"} {
		for name, c := range map[string]struct {
			missed, undo, answer bool
			from                 time.Duration // when it ends, or up to a second later
			says                 string
		}{
			"missed events, brought back": {missed: true, undo: true, from: timeout, says: `"open"`},
			"brought back":                {undo: true, from: timeout, says: `"open"`},
			"brought back and answered":   {undo: true, answer: true, from: undone, says: `"yes"`},
			"deleted for good":            {from: timeout}, // nothing makes it read before
			"missed events, deleted":      {missed: true, from: sharingdomain.UndoWindow},
		} {
			t.Run(on+", "+name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					h := newDeletedWait(t)
					wait, w, r := h.on(t, on)
					ended := make(chan error, 1)
					h.store.after = func() { h.remove(t, c.missed) }
					began := time.Now()
					go func() {
						ended <- wait(w, r, h.p)
					}()
					if c.undo {
						time.Sleep(undone)
						h.must(t, h.Library.Restore(t.Context(), h.p.Owner, h.post.ThreadID))
					}
					if c.answer {
						_, err := h.Library.Answer(t.Context(), h.p.Owner, h.post.QuestionIDs[0], library.AnswerInput{Text: "yes"})
						h.must(t, err)
					}
					err := <-ended
					after := time.Since(began)
					if c.says == "" && !kernel.HasReason(err, kernel.ReasonDeleted) || c.says != "" && (err != nil || !strings.Contains(w.Body.String(), c.says)) {
						t.Errorf("heard %q, %v", w.Body.String(), err)
					}
					if after < c.from || after > c.from+time.Second {
						t.Errorf("heard after %v, want %v", after, c.from)
					}
					if n := h.Bus.Stats().Lagged; (n == 1) != c.missed || h.store.after != nil {
						t.Errorf("%d waits missed events", n)
					}
				})
			})
		}
	}
}

// Questions of other artifacts don't make a wait on a post read again while
// its own artifact is deleted, whether it knows that artifact or began after
// the delete.
func TestOtherQuestionsLeaveADeletedPostWaitAlone(t *testing.T) {
	for name, known := range map[string]bool{"deleted during the wait": true, "deleted before it": false} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newDeletedWait(t)
				if known {
					h.store.after = func() { h.remove(t, true) }
				} else {
					h.remove(t, false)
				}
				wait, w, r := h.on(t, "post")
				ended := make(chan error, 1)
				go func() { ended <- wait(w, r, h.p) }()
				time.Sleep(library.DeletedRead / 2)
				synctest.Wait()
				before := h.store.posts.Load()
				agent := actor(h.p)
				for i := range 10 {
					other, err := h.Library.Ask(t.Context(), agent, library.AskInput{Text: "Other?", RetryID: "o" + strconv.Itoa(i), NewThread: true, Title: "Other"})
					h.must(t, err)
					h.must(t, h.Library.Dismiss(t.Context(), h.p.Owner, other.QuestionID))
					synctest.Wait()
				}
				if n := h.store.posts.Load() - before; n != 0 {
					t.Errorf("other questions made it read %d times", n)
				}
				if err := <-ended; !kernel.HasReason(err, kernel.ReasonDeleted) {
					t.Errorf("heard %v", err)
				}
			})
		})
	}
}
