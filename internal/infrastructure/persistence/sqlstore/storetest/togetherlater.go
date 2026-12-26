package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An attached artifact that was deleted and comes back opens to agents again
// only for who was in, and could edit, all the while: what somebody attached
// ended when they left, also when they are in again. What the owner attached
// too comes back.
func testTogetherRejoined(t *testing.T, s Store) {
	withAccounts(t, s)
	lib := libraryOver(s.Library())
	for name, c := range map[string]struct {
		state, role string
		accepted    time.Time
		want        int
	}{
		"stayed":        {librarydomain.ShareIn, librarydomain.RoleEdit, t0, 1},
		"left":          {librarydomain.ShareLeft, librarydomain.RoleEdit, t0, 0},
		"in again":      {librarydomain.ShareIn, librarydomain.RoleEdit, t0.Add(time.Hour), 0},
		"only views it": {librarydomain.ShareIn, librarydomain.RoleView, t0, 0},
	} {
		w := newAgentWork(t, s, "Plan, "+name, false)
		a := editor(t, s, owner, w.thread, guest)
		hers, both := note(t, s, "Hers, "+name, guest), note(t, s, "Both, "+name, guest)
		attachAs(t, s, w, &a, hers, both)
		attachAs(t, s, w, nil, both)
		must(t, lib.Delete(ctx, owner, hers))
		must(t, lib.Delete(ctx, owner, both))
		p := opened(owner, w.thread, guest)
		p.State, p.Role, p.AcceptedAt = c.state, c.role, c.accepted
		must(t, s.Sharing().SaveSharePerson(ctx, p))
		must(t, lib.Restore(ctx, owner, hers))
		must(t, lib.Restore(ctx, owner, both))
		if left := granted(t, s); left[hers] != c.want || left[both] != 1 {
			t.Errorf("%s: %d grants on hers, want %d; %d on both, want 1", name, left[hers], c.want, left[both])
		}
	}
}

// heldUp is a store whose next transaction starts after between: another
// change came first.
type heldUp struct {
	library.Store
	between func()
}

func (s *heldUp) InTx(ctx context.Context, fn func(library.Repo) error) error {
	if f := s.between; f != nil {
		s.between = nil
		f()
	}
	return s.Store.InTx(ctx, fn)
}

// secondVersion adds a version to the agent's artifact, so the first can be put back.
func secondVersion(t *testing.T, s Store, w agentWork) {
	t.Helper()
	th, err := s.Library().GetThread(ctx, owner, w.thread)
	must(t, err)
	seq, err := th.AddPost(t0)
	must(t, err)
	must(t, s.Library().UpdateThread(ctx, th))
	must(t, s.Library().CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: th.ID, Seq: seq, Title: "Two",
		SessionID: w.a.SessionID, RetryID: "two", CreatedAt: t0}))
}

// What an invited person writes is news to the owner who read just before it
// was stored, however long before that it came in, and also within the same
// millisecond. It is no news to who wrote it, and the owner can read it.
func testTogetherWroteLate(t *testing.T, s Store) {
	withAccounts(t, s)
	clock := kernel.NewFakeClock(t0)
	over := func(store library.Store) *library.Service {
		return library.NewService(library.Deps{Store: store, Files: storedFiles{}, Renderer: plainText{}, Clock: clock, Publisher: eventlog.NewBus(0)})
	}
	slow := &heldUp{Store: s.Library()}
	lib, late := over(s.Library()), over(slow)
	calls := map[string]func(w agentWork, x library.Reach, mine string) error{
		"answer": func(w agentWork, x library.Reach, _ string) error {
			_, err := late.AnswerAs(ctx, x, w.open, library.AnswerInput{Text: "yes"})
			return err
		},
		"comment": func(w agentWork, x library.Reach, _ string) error {
			_, err := late.AddReplyAs(ctx, x, library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "hm"})
			return err
		},
		"send": func(w agentWork, x library.Reach, _ string) error {
			_, err := late.SendAnswersAs(ctx, x, library.SendAnswersInput{SendID: "send-" + w.open, Answers: []library.QueuedAnswer{{QuestionID: w.open, Text: "yes"}}})
			return err
		},
		"take back": func(_ agentWork, x library.Reach, mine string) error { return late.TakeBackAs(ctx, x, mine) },
		"put back": func(_ agentWork, x library.Reach, _ string) error {
			_, err := late.PutBackAs(ctx, x, library.PutBackInput{Version: 1, BaseVersion: 2})
			return err
		},
	}
	for name, call := range calls {
		for _, after := range []time.Duration{time.Minute, 0} {
			w := newAgentWork(t, s, name+after.String(), false)
			secondVersion(t, s, w)
			x := editor(t, s, owner, w.thread, guest)
			mine, err := lib.AddReplyAs(ctx, x, library.ReplyInput{PostID: w.post, Kind: librarydomain.ReplyNote, Text: "first"})
			must(t, err)
			slow.between = func() {
				clock.Advance(time.Minute)
				must(t, lib.MarkRead(ctx, owner, w.thread))
				clock.Advance(after)
			}
			must(t, call(w, x, mine.ReplyID))
			th, err := s.Library().GetThread(ctx, owner, w.thread)
			must(t, err)
			marks, err := s.Library().MemberMarks(ctx, x)
			must(t, err)
			if !th.Unread() || th.UpdatedAt.After(marks.ReadAt) {
				t.Errorf("%s, %v after the owner read: changed %v, read %v by the owner and %v by who wrote", name, after, th.UpdatedAt, th.ReadAt, marks.ReadAt)
			}
			must(t, lib.MarkRead(ctx, owner, w.thread))
			if th, err = s.Library().GetThread(ctx, owner, w.thread); err != nil || th.Unread() {
				t.Errorf("%s: the owner read it and it is still news: %v", name, err)
			}
		}
	}
}
