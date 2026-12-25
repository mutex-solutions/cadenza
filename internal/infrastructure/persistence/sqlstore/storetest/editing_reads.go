package storetest

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What agents editing together read: unread replies, what they picked up and
// the questions still open.

// LeftUnread lists the artifacts other sessions made on the computer with
// their session, and says when the latest reply for that session nobody
// picked up was sent.
func testLeftUnread(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	r := s.Library()
	next := library.Actor{Owner: owner, MachineID: w.a.MachineID, SessionID: "s_next", Agent: w.a.Agent}
	left := func(a library.Actor, window int) []library.LeftCandidate {
		t.Helper()
		got, err := r.LeftUnread(ctx, a, window)
		must(t, err)
		return got
	}
	got := left(next, 100)
	if len(got) != 1 || got[0].ThreadID != w.thread || got[0].SessionID != w.a.SessionID || !got[0].Found || got[0].Title != "Plan" ||
		!got[0].Sent.IsZero() || got[0].OwnCwd != "" {
		t.Fatalf("with nothing sent: %+v", got)
	}
	made, err := s.Access().GetAgentSession(ctx, owner, w.a.SessionID)
	must(t, err)
	if c := got[0]; c.Agent != made.Agent || c.Cwd != made.Cwd || c.Repo != made.Repo || !c.SessionCreatedAt.Equal(made.CreatedAt) {
		t.Fatalf("the session of the artifact: %+v, want %+v", c, made)
	}
	testLeftUnreadReplies(t, s, w, next)
}

func testLeftUnreadReplies(t *testing.T, s Store, w editWork, next library.Actor) {
	r := s.Library()
	left := func(a library.Actor, window int) []library.LeftCandidate {
		t.Helper()
		got, err := r.LeftUnread(ctx, a, window)
		must(t, err)
		return got
	}
	reply := func(id, sessionID string, seq int64, at time.Time) {
		t.Helper()
		must(t, r.CreateReply(ctx, &library.Reply{ID: id, Owner: owner, ThreadID: w.thread, PostID: w.post, SessionID: sessionID,
			Kind: librarydomain.ReplyNote, Text: "note", Seq: seq, CreatedAt: at}))
	}
	reply("r_editor", w.ed.SessionID, 1, t0)
	if got := left(next, 100); len(got) != 1 || !got[0].Sent.IsZero() {
		t.Fatalf("a reply for a session that did not make the artifact counts: %+v", got)
	}
	reply("r_maker", w.a.SessionID, 2, t0.Add(time.Minute))
	reply("r_maker2", w.a.SessionID, 3, t0.Add(time.Hour))
	if got := left(next, 100); len(got) != 1 || !got[0].Sent.Equal(t0.Add(time.Hour)) {
		t.Fatalf("the latest unread reply: %+v", got)
	}
	for name, a := range map[string]library.Actor{
		"the session it is for": w.a,
		"another computer":      {Owner: owner, MachineID: "m_other", SessionID: "s_next"},
		"another account":       {Owner: "o_2", MachineID: w.a.MachineID, SessionID: "s_next"},
	} {
		if got := left(a, 100); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := left(next, 0); len(got) != 0 {
		t.Fatalf("a window of no artifacts: %+v", got)
	}
	for _, id := range []string{"r_maker", "r_maker2"} {
		if ok, err := r.MarkReplyDelivered(ctx, owner, id, t0); err != nil || !ok {
			t.Fatalf("pick up: %v %v", ok, err)
		}
	}
	if got := left(next, 100); len(got) != 1 || !got[0].Sent.IsZero() {
		t.Fatalf("replies that were picked up count: %+v", got)
	}
}

// PickedUp lists only what the agent picked up, the latest limit of them
// oldest first, each with its question and whom it was for.
func testPickedUp(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	r := s.Library()
	must(t, r.CreateQuestion(ctx, &library.Question{ID: "q_pick", Owner: owner, ThreadID: w.thread, PostID: w.post, SessionID: w.a.SessionID,
		Detail: library.QuestionDetail{Key: "ship"}, Text: "Ship?", Status: librarydomain.QuestionOpen, RetryID: "q_pick", CreatedAt: t0}))
	for i, x := range []struct{ id, question, session string }{
		{"r_1", "q_pick", w.a.SessionID}, {"r_2", "", w.a.SessionID}, {"r_3", "", "s_gone"}, {"r_unread", "", w.a.SessionID},
	} {
		must(t, r.CreateReply(ctx, &library.Reply{ID: x.id, Owner: owner, ThreadID: w.thread, PostID: w.post, QuestionID: x.question,
			SessionID: x.session, Kind: librarydomain.ReplyNote, Text: x.id, Seq: int64(i + 1), CreatedAt: t0}))
		if x.id != "r_unread" {
			if ok, err := r.MarkReplyDelivered(ctx, owner, x.id, t0); err != nil || !ok {
				t.Fatalf("pick up %s: %v %v", x.id, ok, err)
			}
		}
	}
	_, machine, err := s.Access().GetAgentSessionNamed(ctx, owner, w.a.SessionID)
	must(t, err)
	testPickedUpList(t, s, w, machine)
}

func testPickedUpList(t *testing.T, s Store, w editWork, machine string) {
	r := s.Library()
	for _, c := range []struct {
		o      kernel.OwnerID
		before string
		limit  int
		want   string
	}{
		{owner, "", 10, "r_1 r_2 r_3"}, {owner, "", 2, "r_2 r_3"}, {"o_2", "", 10, ""},
		{owner, "r_3", 10, "r_1 r_2"}, {owner, "r_3", 1, "r_2"}, {owner, "r_1", 10, ""},
	} {
		got, err := r.PickedUp(ctx, c.o, w.thread, c.before, c.limit)
		must(t, err)
		var ids []string
		for _, p := range got {
			ids = append(ids, p.ID)
		}
		if strings.Join(ids, " ") != c.want {
			t.Fatalf("picked up for %s before %q with limit %d: %v, want %s", c.o, c.before, c.limit, ids, c.want)
		}
	}
	// Only a reply that was picked up in this artifact, by this owner, starts a page.
	for _, c := range []struct {
		o      kernel.OwnerID
		before string
	}{{owner, "r_unread"}, {owner, "r_none"}, {"o_2", "r_3"}} {
		if _, err := r.PickedUp(ctx, c.o, w.thread, c.before, 10); !kernel.Is(err, kernel.KindNotFound) {
			t.Fatalf("a page before %s for %s: %v, want not found", c.before, c.o, err)
		}
	}
	if _, err := r.PickedUp(ctx, owner, "t_other", "r_3", 10); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a page before another artifact's reply: %v, want not found", err)
	}
	got, err := r.PickedUp(ctx, owner, w.thread, "", 10)
	must(t, err)
	about := []string{got[0].Question, got[0].Key, got[0].ForAgent, got[0].ForMachine, got[1].Question, got[1].Key, got[2].ForAgent, got[2].ForMachine}
	if want := []string{"Ship?", "ship", w.a.Agent, machine, "", "", "", ""}; !slices.Equal(about, want) || machine == "" {
		t.Fatalf("the question, its key, the agent and the computer it was for: %q, want %q", about, want)
	}
	if !got[0].Asked || got[1].Asked {
		t.Fatalf("which replies answer a question: %t %t, want true false", got[0].Asked, got[1].Asked)
	}
}

// OpenQuestionsBefore lists what still waits on the versions before one: no
// review, no closed question, none of that version or a later one, none of
// another artifact or account.
func testOpenQuestionsBefore(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	other := newAgentWork(t, s, "Notes", false)
	r := s.Library()
	post := func(id, threadID string, seq int) {
		t.Helper()
		must(t, r.CreatePost(ctx, &library.Post{ID: id, Owner: owner, ThreadID: threadID, Seq: seq, Title: "t", SessionID: w.a.SessionID,
			RetryID: id, CreatedAt: t0}))
	}
	post("p_v2", w.thread, 2)
	post("p_v3", w.thread, 3)
	for _, q := range []library.Question{
		{ID: "q_late", PostID: "p_v2", Ordinal: 2}, {ID: "q_first", PostID: w.post, Ordinal: 1}, {ID: "q_early", PostID: "p_v2", Ordinal: 1},
		{ID: "q_review", PostID: w.post, Review: true}, {ID: "q_closed", PostID: w.post, Ordinal: 2, Status: librarydomain.QuestionAnswered},
		{ID: "q_now", PostID: "p_v3", Ordinal: 1}, {ID: "q_elsewhere", PostID: other.post, ThreadID: other.thread, Ordinal: 1},
	} {
		if q.Status == "" {
			q.Status = librarydomain.QuestionOpen
		}
		if q.ThreadID == "" {
			q.ThreadID = w.thread
		}
		q.Owner, q.SessionID, q.RetryID, q.Text, q.CreatedAt = owner, w.a.SessionID, q.ID, "OK?", t0
		must(t, r.CreateQuestion(ctx, &q))
	}
	ids := func(o kernel.OwnerID, seq int) string {
		t.Helper()
		qs, err := r.OpenQuestionsBefore(ctx, o, w.thread, seq)
		must(t, err)
		var got []string
		for i := range qs {
			// The fixture's own question has an id made for it.
			if len(qs[i].ID) < 12 {
				got = append(got, qs[i].ID)
			}
		}
		return strings.Join(got, " ")
	}
	if got := ids(owner, 3); got != "q_first q_early q_late" {
		t.Fatalf("open before version 3: %q", got)
	}
	if got := ids(owner, 2); got != "q_first" {
		t.Fatalf("open before version 2: %q", got)
	}
	if got := ids(owner, 1) + ids("o_2", 3); got != "" {
		t.Fatalf("before the first version, or for another account: %q", got)
	}
}
