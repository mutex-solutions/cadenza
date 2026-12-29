package notify_test

import (
	"errors"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// again handles evs once more, as a server does that starts after one that
// ended without saving how far it was, and returns how many notifications that sent.
func (w *team) again(t *testing.T, evs []eventlogdomain.Event) int {
	t.Helper()
	before := len(w.Push.Messages())
	for _, ev := range evs {
		noErr(t, w.Notify.Handle(ctx, ev))
	}
	return len(w.Push.Messages()) - before
}

func waiting(sub *eventlog.Subscription) (evs []eventlogdomain.Event) {
	for len(sub.C) > 0 {
		evs = append(evs, <-sub.C)
	}
	return evs
}

// A version that came too soon after the last notification stays silent when
// it is handled again later: the pause goes by when it was posted.
func TestAVersionHeldBackStaysSilentAfterARestart(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleView)
	w.phone(t, w.ana, "ana")
	sub := w.Bus.SubscribeTo(w.ana, 100)
	defer sub.Close()
	plan := w.post(t, "", "New")
	w.Clock.Advance(library.PostGrace)
	evs := waiting(sub)
	if n := w.again(t, evs); n != 1 {
		t.Fatalf("the first version rang %d times", n)
	}
	w.Clock.Advance(time.Minute)
	w.post(t, plan, "New")
	w.Clock.Advance(library.PostGrace)
	second := waiting(sub)
	if n := w.again(t, second); n != 0 {
		t.Fatalf("a version a minute after the first rang %d times", n)
	}
	evs = append(evs, second...)
	w.Clock.Advance(20 * time.Minute)
	if n := w.again(t, evs); n != 0 {
		t.Errorf("after the restart %d notifications about versions long over", n)
	}
	// One was posted just before the server ended: nobody has heard of it.
	w.post(t, plan, "New")
	evs = append(evs, waiting(sub)...)
	w.Clock.Advance(20 * time.Minute)
	if n := w.again(t, evs); n != 1 {
		t.Errorf("after another restart %d notifications, want the one nobody had heard of", n)
	}
	if n := w.again(t, evs); n != 0 {
		t.Errorf("after a third restart %d notifications", n)
	}
}

// The same holds for what people do in an artifact: comments soon after one
// another ring once, however often the events are handled.
func TestACommentHeldBackStaysSilentAfterARestart(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleEdit)
	w.phone(t, w.ana, "ana")
	sub := w.Bus.SubscribeTo(w.ana, 100)
	defer sub.Close()
	posts, err := w.Store.Library().ListPosts(ctx, w.ana, w.plan)
	noErr(t, err)
	x, err := w.Library.Resolve(ctx, library.Caller{Account: w.mai}, w.plan, librarydomain.RoleView)
	noErr(t, err)
	var evs []eventlogdomain.Event
	for i, want := range []int{1, 0} {
		_, err := w.Library.AddReplyAs(ctx, x, library.ReplyInput{PostID: posts[0].ID, Kind: librarydomain.ReplyNote, Text: "hm"})
		noErr(t, err)
		got := waiting(sub)
		if n := w.again(t, got); n != want {
			t.Fatalf("comment %d rang %d times, want %d", i+1, n, want)
		}
		evs = append(evs, got...)
		w.Clock.Advance(time.Minute)
	}
	w.Clock.Advance(20 * time.Minute)
	if n := w.again(t, evs); n != 0 {
		t.Errorf("after the restart %d notifications about comments that had been told", n)
	}
}

// The account's sends take so long that its queue is five minutes behind: a
// version made after the pause rings, one made within it doesn't, however late
// each is handled.
func TestAVersionAfterThePauseRingsWhenTheQueueIsBehind(t *testing.T) {
	const behind = 5 * time.Minute
	for name, handledAfter := range map[string]time.Duration{"still as far behind": 3 * time.Minute, "caught up at once": 0} {
		t.Run(name, func(t *testing.T) {
			w := setupTeam(t, librarydomain.RoleView)
			w.phone(t, w.ana, "ana")
			sub := w.Bus.SubscribeTo(w.ana, 100)
			defer sub.Close()
			plan := w.post(t, "", "New")
			first := waiting(sub)
			w.Clock.Advance(time.Minute)
			w.post(t, plan, "New")
			within := waiting(sub)
			w.Clock.Advance(2 * time.Minute)
			w.post(t, plan, "New")
			after := waiting(sub)
			w.Clock.Advance(behind - 3*time.Minute)
			if n := w.again(t, first); n != 1 {
				t.Fatalf("the first version rang %d times", n)
			}
			w.Clock.Advance(handledAfter / 3)
			if n := w.again(t, within); n != 0 {
				t.Errorf("a version a minute after the first rang %d times", n)
			}
			w.Clock.Advance(handledAfter * 2 / 3)
			if n := w.again(t, after); n != 1 {
				t.Errorf("a version three minutes after the first rang %d times, want 1", n)
			}
			w.Clock.Advance(20 * time.Minute)
			if n := w.again(t, append(append(first, within...), after...)); n != 0 {
				t.Errorf("after a restart %d notifications", n)
			}
		})
	}
}

// A question that is sent again later was due when it was asked: a version made
// after the pause rings, though the question arrived after that.
func TestAVersionRingsAfterAQuestionThatArrivedLate(t *testing.T) {
	e, _, a := setup(t)
	sub := e.Bus.Subscribe(100)
	defer sub.Close()
	first, err := e.Library.Show(ctx, a, library.ShowInput{Title: "Task", RetryID: "r1", Attachments: []library.AttachmentInput{file(t, e, a)}})
	noErr(t, err)
	e.Push.Fail = errors.New("503")
	_, err = e.Library.Ask(ctx, a, library.AskInput{ThreadID: first.ThreadID, PostID: first.PostID, Text: "Ship?", Waiting: true, RetryID: "ask"})
	noErr(t, err)
	drain(t, e, sub)
	e.Clock.Advance(3 * time.Minute)
	_, err = e.Library.Show(ctx, a, library.ShowInput{Title: "progress", ThreadID: first.ThreadID, RetryID: "r2", Attachments: []library.AttachmentInput{file(t, e, a)}})
	noErr(t, err)
	e.Push.Fail = nil
	e.Clock.Advance(time.Minute)
	noErr(t, e.Notify.Tick(ctx))
	if n := len(e.Push.Messages()); n != 1 {
		t.Fatalf("the question arrived %d times", n)
	}
	drain(t, e, sub)
	if n := len(e.Push.Messages()); n != 2 {
		t.Errorf("%d notifications, want the question and the version", n)
	}
}
