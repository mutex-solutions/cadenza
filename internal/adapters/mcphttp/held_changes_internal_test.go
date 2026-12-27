package mcphttp

// What a held wait of a cloud agent hears of changes that come while it
// waits, on a clock of the test's own.

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// askedWait is a question on a post, and the backend of the session that asked.
type askedWait struct {
	*testkit.Env
	owner kernel.OwnerID
	post  library.ShowOutput
	b     *backend
}

func newAskedWait(t *testing.T) *askedWait {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	key, a := e.Session(t, e.Machine(t, "vm"), "s1")
	post, err := e.Library.Show(t.Context(), a, library.ShowInput{Title: "Plan", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}},
		Questions:   []library.PostQuestion{{Text: "One?"}}})
	if err != nil {
		t.Fatal(err)
	}
	return &askedWait{Env: e, owner: owner, post: post, b: &backend{d: Deps{Access: e.Access, Library: e.Library, Sharing: e.Sharing, Bus: e.Bus},
		client: t.Context(), key: key, p: &accessdomain.Principal{Owner: owner, SessionID: a.SessionID, MachineID: a.MachineID, Agent: a.Agent}}}
}

// watched runs once, after a read of an artifact and before a pick-up.
type watched struct {
	library.Store
	afterRead, beforePickUp func()
}

func once(f *func()) {
	if run := *f; run != nil {
		*f = nil
		run()
	}
}

func (s *watched) GetThread(ctx context.Context, owner kernel.OwnerID, id string) (*library.Thread, error) {
	t, err := s.Store.GetThread(ctx, owner, id)
	once(&s.afterRead)
	return t, err
}

func (s *watched) InTx(ctx context.Context, fn func(library.Repo) error) error {
	once(&s.beforePickUp)
	return s.Store.InTx(ctx, fn)
}

// watch has the wait read through the store it returns.
func (w *askedWait) watch() *watched {
	s := &watched{Store: w.Store.Library()}
	w.b.d.Library = library.NewService(library.Deps{Store: s, Files: w.Files, Templates: w.Catalog, Renderer: testkit.Markdown{},
		Clock: w.Clock, Publisher: w.Bus, Permissions: w.Permission, Sessions: w.Access, Quota: w.Accounts, BaseURL: w.BaseURL})
	return s
}

// editor is another session, which the owner lets edit the artifact.
func (w *askedWait) editor(t *testing.T) (key string, a library.Actor) {
	t.Helper()
	key, a = w.Session(t, w.Machine(t, "macbook"), "s2")
	req, err := w.Library.RequestAccess(t.Context(), a, w.post.ThreadID, "to help", true)
	must(t, err)
	must(t, w.Permission.DecideRequest(t.Context(), w.owner, req.RequestID, permissiondomain.DecisionAllowEdit))
	return key, a
}

func (w *askedWait) answer(t *testing.T, in library.AnswerInput) string {
	t.Helper()
	out, err := w.Library.Answer(t.Context(), w.owner, w.post.QuestionIDs[0], in)
	must(t, err)
	return out.ReplyID
}

func (w *askedWait) remove(t *testing.T) {
	must(t, w.Library.Delete(t.Context(), w.owner, w.post.ThreadID))
}
func (w *askedWait) undo(t *testing.T) {
	must(t, w.Library.Restore(t.Context(), w.owner, w.post.ThreadID))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Error(err)
	}
}

// heard is what a wait told the agent, and after how long.
type heard struct {
	status string
	answer string
	err    error
	after  time.Duration
}

// wait holds a wait of 20 seconds on id while the owner does steps.
func (w *askedWait) wait(id string, steps func()) heard {
	return w.waitFor(id, 20*time.Second, steps)
}

func (w *askedWait) waitFor(id string, d time.Duration, steps func()) heard {
	got := make(chan heard, 1)
	began := time.Now()
	go func() {
		out, err := w.b.Wait(w.b.client, id, d, noPictures)
		h := heard{err: err, after: time.Since(began)}
		switch x := out.(type) {
		case spec.WaitOutput:
			h.status = x.Status
			if x.Answer != nil {
				h.answer = x.Answer.Text
			}
		case spec.PostAnswers:
			h.status = x.Status
			if x.Items[0].Answer != nil {
				h.answer = x.Items[0].Answer.Text
			}
		case spec.AgentShareOutput:
			h.status = x.Status
		}
		got <- h
	}()
	synctest.Wait()
	steps()
	return <-got
}

// onBoth runs test on a wait for a question and one for its post; done is
// what the wait says once the question is answered.
func onBoth(t *testing.T, test func(t *testing.T, w *askedWait, id, done string)) {
	for _, on := range []string{"question", "post"} {
		t.Run(on, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w := newAskedWait(t)
				if on == "post" {
					test(t, w, w.post.PostID, spec.AnswersClosed)
					return
				}
				test(t, w, w.post.QuestionIDs[0], spec.QuestionAnswered)
			})
		})
	}
}

// saysDeleted reports whether h is the refusal of a deleted artifact, heard
// between from and a second later: the state is read every second.
func (h heard) saysDeleted(from time.Duration) bool {
	return kernel.HasReason(h.err, kernel.ReasonDeleted) && h.in(from)
}

func (h heard) in(from time.Duration) bool { return h.after >= from && h.after <= from+time.Second }

func TestAWaitOutlastsADeleteUndoneSecondsLater(t *testing.T) {
	onBoth(t, func(t *testing.T, w *askedWait, id, done string) {
		if h := w.wait(id, func() { w.remove(t); time.Sleep(5 * time.Second); w.undo(t) }); h.err != nil || h.status != spec.QuestionOpen || h.after != 20*time.Second {
			t.Errorf("deleted and brought back: %+v", h)
		}
		if h := w.wait(id, func() { w.remove(t) }); !h.saysDeleted(sharingdomain.UndoWindow) {
			t.Errorf("deleted for good: %+v", h)
		}
		w.undo(t)
		if h := w.wait(id, func() { time.Sleep(15 * time.Second); w.remove(t) }); !h.saysDeleted(20 * time.Second) {
			t.Errorf("deleted shortly before the deadline: %+v", h)
		}
		w.undo(t)
		// A second delete counts from its own start.
		if h := w.wait(id, func() {
			w.remove(t)
			time.Sleep(4500 * time.Millisecond)
			w.undo(t)
			time.Sleep(2 * time.Second)
			w.remove(t)
		}); !h.saysDeleted(6500*time.Millisecond + sharingdomain.UndoWindow) {
			t.Errorf("deleted, brought back, deleted: %+v", h)
		}
		w.undo(t)
		if h := w.wait(id, func() {
			w.remove(t)
			time.Sleep(4500 * time.Millisecond)
			w.undo(t)
			w.answer(t, library.AnswerInput{Text: "yes"})
		}); h.err != nil || h.status != done || h.answer != "yes" || h.after != 4500*time.Millisecond {
			t.Errorf("answered after the undo: %+v", h)
		}
	})
}

// A burst of unrelated changes must not overflow the wait's subscription.
func TestUnrelatedEventsDontOverflowAWait(t *testing.T) {
	onBoth(t, func(t *testing.T, w *askedWait, id, _ string) {
		s := w.watch()
		s.afterRead = func() {
			for i := range 70 {
				_, err := w.Permission.SetLevel(t.Context(), w.owner, permissiondomain.LevelOwnWork+i%2)
				must(t, err)
			}
		}
		h := w.waitFor(id, time.Second, func() {})
		if h.err != nil || h.status != spec.QuestionOpen || s.afterRead != nil {
			t.Fatalf("wait: %+v", h)
		}
		if n := w.Bus.Stats().Lagged; n != 0 {
			t.Errorf("%d waits overflowed on unrelated changes, want 0", n)
		}
	})
}

func (w *askedWait) changes(t *testing.T, n int) {
	t.Helper()
	batch := w.Bus.Batch()
	defer batch.Abort()
	for range n {
		_, err := batch.Append(t.Context(), w.Store.Library(), eventlogdomain.Event{Owner: w.owner, Kind: spec.EventQuestionChanged, ThreadID: w.post.ThreadID, RefID: w.post.QuestionIDs[0], At: w.Clock.Now()})
		must(t, err)
	}
	batch.Commit()
}

func TestAWaitWakesImmediatelyAfterLag(t *testing.T) {
	onBoth(t, func(t *testing.T, w *askedWait, id, done string) {
		w.watch().afterRead = func() { w.changes(t, 70) }
		h := w.wait(id, func() { w.answer(t, library.AnswerInput{Text: "yes"}) })
		if n := w.Bus.Stats().Lagged; n != 1 || h.err != nil || h.status != done || h.answer != "yes" || h.after != 0 {
			t.Errorf("lagged %d times, heard %+v; want one lag and an immediate answer", n, h)
		}
	})
}

func (w *askedWait) otherSend(t *testing.T, count int) func() {
	t.Helper()
	in := library.ShowInput{NewThread: true, Title: "Another plan", RetryID: "other",
		Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"other"}`)}}}
	for i := range count {
		in.Questions = append(in.Questions, library.PostQuestion{Text: fmt.Sprintf("Keep %d?", i)})
	}
	other, err := w.Library.Show(t.Context(), w.b.actor(), in)
	if err != nil || other.ThreadID == w.post.ThreadID {
		t.Fatalf("expected a second artifact: %v", err)
	}
	send := library.SendAnswersInput{SendID: "send-0001"}
	for _, q := range other.QuestionIDs {
		send.Answers = append(send.Answers, library.QueuedAnswer{QuestionID: q, Text: "Yes"})
	}
	return func() {
		_, err := w.Library.SendAnswers(t.Context(), w.owner, other.ThreadID, send)
		must(t, err)
	}
}

func TestOtherThreadsSendAllDoesNotOverflowPostWait(t *testing.T) {
	for _, tc := range []struct {
		name   string
		first  bool
		lagged uint64
	}{
		{"during the first read", true, 0},
		{"after the thread is known", false, 0},
		{"after resubscribing", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w := newAskedWait(t)
				store := w.watch()
				if tc.first {
					send := w.otherSend(t, 8)
					store.afterRead = func() {
						send()
						w.answer(t, library.AnswerInput{Text: "yes"})
					}
				} else if tc.lagged > 0 {
					store.afterRead = func() { w.changes(t, 70) }
				}
				h := w.wait(w.post.PostID, func() {
					if !tc.first {
						// Force another read with the thread known and the subscription live.
						store.afterRead = w.otherSend(t, 70)
						w.changes(t, 1)
						synctest.Wait()
						w.answer(t, library.AnswerInput{Text: "yes"})
					}
					if store.afterRead != nil {
						t.Error("did not send the other answers during the read")
					}
				})
				if h.err != nil || h.status != spec.AnswersClosed || h.answer != "yes" || h.after != 0 {
					t.Errorf("wait: %+v", h)
				}
				if n := w.Bus.Stats().Lagged; n != tc.lagged {
					t.Errorf("%d post waits overflowed, want %d before the other thread's answers", n, tc.lagged)
				}
			})
		})
	}
}

// A wait that missed events reads the state at once, also while the artifact
// is deleted.
func TestAWaitThatMissedEventsOutlastsADelete(t *testing.T) {
	onBoth(t, func(t *testing.T, w *askedWait, id, _ string) {
		s := w.watch()
		s.afterRead = func() {
			w.remove(t)
			w.changes(t, 70)
		}
		h := w.wait(id, func() { time.Sleep(5 * time.Second); w.undo(t) })
		if h.err != nil || h.status != spec.QuestionOpen || h.after != 20*time.Second {
			t.Errorf("deleted and brought back: %+v", h)
		}
		if n := w.Bus.Stats().Lagged; n != 1 || s.afterRead != nil {
			t.Errorf("%d waits missed events, want this one", n)
		}
	})
}

// Stopped, by the server or its caller, a wait on a post gives nothing it
// read before: the owner may have taken it back since.
func TestAStoppedPostWaitGivesNoEarlierAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newAskedWait(t)
		both, err := w.Library.Show(t.Context(), w.b.actor(), library.ShowInput{Title: "Two", RetryID: "r2",
			Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}},
			Questions:   []library.PostQuestion{{Text: "One?"}, {Text: "Two?"}}})
		must(t, err)
		w.post = both
		taken := w.answer(t, library.AnswerInput{Text: "yes"})
		serving, stop := context.WithCancel(t.Context())
		w.b.d.StreamContext = func(context.Context) (context.Context, func()) { return serving, func() {} }
		out, err := any(nil), error(nil)
		ended := make(chan struct{})
		go func() { out, err = w.b.Wait(t.Context(), both.PostID, 20*time.Second, noPictures); close(ended) }()
		synctest.Wait()
		must(t, w.Library.TakeBack(t.Context(), w.owner, taken))
		stop()
		<-ended
		if out != nil || !kernel.Is(err, kernel.KindUnavailable) || !strings.Contains(err.Error(), "the server is stopping") {
			t.Errorf("the stopped wait said %+v, %v", out, err)
		}
	})
}

// A stopped wait in a deleted artifact has no state to give.
func TestAStoppedWaitInADeletedArtifactSaysSo(t *testing.T) {
	onBoth(t, func(t *testing.T, w *askedWait, id, _ string) {
		serving, stop := context.WithCancel(t.Context())
		w.b.d.StreamContext = func(context.Context) (context.Context, func()) { return serving, func() {} }
		if h := w.wait(id, func() { w.remove(t); time.Sleep(3 * time.Second); stop() }); !kernel.Is(h.err, kernel.KindUnavailable) || h.after != 3*time.Second {
			t.Errorf("stopped: %+v", h)
		}
	})
}

// Changes without an event of the question: the state is read every second.
func TestAWaitHearsWhatHasNoEventOfItsOwn(t *testing.T) {
	t.Run("an answer sent to another session, once that has it", func(t *testing.T) {
		onBoth(t, func(t *testing.T, w *askedWait, id, done string) {
			_, ed := w.editor(t)
			reply := w.answer(t, library.AnswerInput{Text: "yes", SessionID: ed.SessionID})
			h := w.wait(id, func() {
				time.Sleep(2 * time.Second)
				must(t, w.Library.AckReplies(t.Context(), ed, 0, []string{reply}))
			})
			if h.err != nil || h.status != done || h.answer != "yes" || !h.in(2*time.Second) {
				t.Errorf("heard %+v", h)
			}
		})
	})
	t.Run("the permission to edit, taken away", func(t *testing.T) {
		onBoth(t, func(t *testing.T, w *askedWait, id, _ string) {
			key, ed := w.editor(t)
			post, err := w.Library.Show(t.Context(), ed, library.ShowInput{Title: "Plan", ThreadID: w.post.ThreadID, RetryID: "e1", BaseVersion: 1,
				Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"y"}`)}}, Questions: []library.PostQuestion{{Text: "Mine?"}}})
			must(t, err)
			w.b.key, w.b.p = key, &accessdomain.Principal{Owner: w.owner, SessionID: ed.SessionID, MachineID: ed.MachineID, Agent: ed.Agent}
			if id == w.post.PostID {
				id = post.PostID
			} else {
				id = post.QuestionIDs[0]
			}
			w.answer(t, library.AnswerInput{Text: "not yours"})
			_, err = w.Permission.SetLevel(t.Context(), w.owner, permissiondomain.LevelOwnWork)
			must(t, err)
			grants, err := w.Permission.ArtifactAccess(t.Context(), w.owner, w.post.ThreadID)
			must(t, err)
			h := w.wait(id, func() {
				time.Sleep(2 * time.Second)
				must(t, w.Permission.RemoveGrant(t.Context(), w.owner, grants.Grants[0].ID))
			})
			if h.err == nil || kernel.HasReason(h.err, kernel.ReasonDeleted) || !h.in(2*time.Second) {
				t.Errorf("heard %+v", h)
			}
		})
	})
	t.Run("an access request that expires", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			w := newAskedWait(t)
			_, other := w.Session(t, w.Machine(t, "macbook"), "s2")
			theirs, err := w.Library.Show(t.Context(), other, library.ShowInput{Title: "Theirs", RetryID: "t1",
				Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}}})
			must(t, err)
			req, err := w.Library.RequestAccess(t.Context(), w.b.actor(), theirs.ThreadID, "to read", true)
			must(t, err)
			began := time.Now()
			go func() { time.Sleep(2 * time.Second); w.Clock.Advance(permission.RequestTTL) }()
			out, err := (&opener{b: w.b}).RequestState(t.Context(), req.RequestID, 20*time.Second)
			if h := (heard{after: time.Since(began)}); err != nil || out.Status != spec.OpenExpired || !h.in(2*time.Second) {
				t.Errorf("heard %+v, %v after %v", out, err, h.after)
			}
		})
	})
}

// bubbleClock is the test's own time, which moves while a wait sleeps.
type bubbleClock struct{}

func (bubbleClock) Now() time.Time { return time.Now() }

// A no to a share request is told once Undo is over, which is no event, also
// to a wait that began after the no.
func TestAShareWaitTellsTheNoOnceUndoIsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newAskedWait(t)
		shares := sharing.NewService(sharing.Deps{Store: w.Store.Sharing(), Artifacts: w.Library, Clock: bubbleClock{}, Publisher: w.Bus})
		w.b.d.Sharing = shares
		req := &sharingdomain.PublishRequest{ID: "pr_1", Owner: w.owner, SessionID: w.b.p.SessionID, MachineID: w.b.p.MachineID, Agent: w.b.p.Agent,
			ArtifactID: w.post.ThreadID, Dest: sharingdomain.DestPerson, To: "@mai", Status: sharingdomain.RequestOpen, CreatedAt: time.Now()}
		must(t, w.Store.Sharing().InTx(t.Context(), func(r sharing.Repo) error { return r.CreatePublishRequest(t.Context(), req) }))
		_, err := shares.DecidePublish(t.Context(), w.owner, req.ID, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny, Version: 0})
		must(t, err)
		time.Sleep(9 * time.Second)
		if h := w.wait(req.ID, func() {}); h.err != nil || h.status != spec.ShareDenied || !h.in(time.Second) {
			t.Fatalf("heard %+v", h)
		}
	})
}

// The owner takes a correction back as the wait picks it up: the answer it
// corrected stands, also when no time is left.
func TestAWaitGivesTheAnswerThatStandsWhenACorrectionIsTakenBack(t *testing.T) {
	for _, d := range []time.Duration{20 * time.Second, 0} {
		t.Run(d.String(), func(t *testing.T) {
			onBoth(t, func(t *testing.T, w *askedWait, id, done string) {
				first := w.answer(t, library.AnswerInput{Text: "first"})
				must(t, w.Library.AckReplies(t.Context(), w.b.actor(), 0, []string{first}))
				second := w.answer(t, library.AnswerInput{Text: "second", Again: true})
				s := w.watch()
				s.beforePickUp = func() { must(t, w.Library.TakeBack(t.Context(), w.owner, second)) }
				h := w.waitFor(id, d, func() {})
				if h.err != nil || h.status != done || h.answer != "first" || !h.in(0) || s.beforePickUp != nil {
					t.Errorf("heard %+v", h)
				}
			})
		})
	}
}
