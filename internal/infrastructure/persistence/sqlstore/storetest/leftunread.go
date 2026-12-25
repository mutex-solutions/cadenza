// What an agent's empty inbox looks through: its latest sessions on the
// computer, when each last asked, and the replies nobody picked up for them.

package storetest

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// LeftUnread lists the artifacts with a reply nobody picked up for a session
// of the agent on the computer, whoever made the artifact, with when the
// latest was sent.
func testLeftUnread(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	r := s.Library()
	_, editor := seedOn(t, s, w.a.MachineID)
	_, nextID := seedOn(t, s, w.a.MachineID)
	next := library.Actor{Owner: owner, MachineID: w.a.MachineID, SessionID: nextID, Agent: w.a.Agent}
	// waits is when the latest reply was sent, by the session it waits for.
	waits := func(a library.Actor) map[string]time.Time {
		t.Helper()
		got, err := r.LeftUnread(ctx, a, 50)
		must(t, err)
		art := permissiondomain.Artifact{ID: w.thread, Owner: a.Owner, Author: permissiondomain.AuthorAgent, MachineID: w.a.MachineID,
			SessionID: w.a.SessionID, CreatedAt: t0}
		sent := map[string]time.Time{}
		for _, x := range got.Waiting {
			sent[x.For.ID] = x.Sent
			if x.Artifact != art || x.Title != "Plan" || x.Kind != librarydomain.KindPost || !x.For.StartedAt.Equal(t0) {
				t.Errorf("what waits: %+v", x)
			}
		}
		if len(sent) != len(got.Waiting) {
			t.Errorf("each session once: %+v", got)
		}
		return sent
	}
	same := func(when string, a library.Actor, want map[string]time.Time) {
		t.Helper()
		if got := waits(a); !maps.EqualFunc(got, want, time.Time.Equal) {
			t.Fatalf("%s: %v, want %v", when, got, want)
		}
	}
	reply := func(id, sessionID string, seq int64, at time.Time) {
		t.Helper()
		must(t, r.CreateReply(ctx, &library.Reply{ID: id, Owner: owner, ThreadID: w.thread, PostID: w.post, SessionID: sessionID,
			Kind: librarydomain.ReplyNote, Text: "note", Seq: seq, CreatedAt: at}))
	}
	same("with nothing sent", next, nil)
	reply("r_elsewhere", w.ed.SessionID, 1, t0)
	same("a reply for a session on another computer", next, nil)
	reply("r_editor", editor, 2, t0.Add(time.Minute))
	reply("r_maker", w.a.SessionID, 3, t0.Add(2*time.Minute))
	reply("r_maker2", w.a.SessionID, 4, t0.Add(time.Hour))
	same("for the maker and the editor, each with its latest", next, map[string]time.Time{editor: t0.Add(time.Minute), w.a.SessionID: t0.Add(time.Hour)})
	same("another computer", library.Actor{Owner: owner, MachineID: "m_other", SessionID: nextID, Agent: w.a.Agent}, nil)
	same("another account", library.Actor{Owner: "o_2", MachineID: w.a.MachineID, SessionID: nextID, Agent: w.a.Agent}, nil)
	same("another agent", library.Actor{Owner: owner, MachineID: w.a.MachineID, SessionID: nextID, Agent: "codex"}, nil)
	same("the maker asks: its own are listed too", w.a, map[string]time.Time{editor: t0.Add(time.Minute), w.a.SessionID: t0.Add(time.Hour)})
	testLeftUnreadAsked(t, s, w, next)
	for _, id := range []string{"r_maker", "r_maker2"} {
		if ok, err := r.MarkReplyDelivered(ctx, owner, id, t0); err != nil || !ok {
			t.Fatalf("pick up: %v %v", ok, err)
		}
	}
	same("after the maker picked its replies up", next, map[string]time.Time{editor: t0.Add(time.Minute)})
	th, err := r.GetThread(ctx, owner, w.thread)
	must(t, err)
	th.Status = librarydomain.ThreadArchived
	must(t, r.UpdateThread(ctx, th))
	same("an archived artifact", next, nil)
}

// testLeftUnreadAsked: each session comes once, with when it
// last asked something it did not take back; only the latest of them are
// looked through.
func testLeftUnreadAsked(t *testing.T, s Store, w editWork, next library.Actor) {
	r := s.Library()
	later := func(agent string, at time.Time) string {
		t.Helper()
		as := &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: owner, MachineID: w.a.MachineID, Agent: agent, ExternalID: kernel.NewID("x"),
			KeyHash: kernel.NewID("k"), Cwd: "/w/shop", Repo: "shop", CreatedAt: at, LastUsedAt: at}
		must(t, s.Access().CreateAgentSession(ctx, as))
		return as.ID
	}
	ask := func(session, status string, at time.Time) {
		t.Helper()
		id := kernel.NewID("q")
		must(t, r.CreateQuestion(ctx, &library.Question{ID: id, Owner: owner, ThreadID: w.thread, SessionID: session, Text: "OK?", Status: status,
			RetryID: id, CreatedAt: at}))
	}
	asked, withdrew, silent := later(w.a.Agent, t0.Add(time.Hour)), later(w.a.Agent, t0.Add(2*time.Hour)), later(w.a.Agent, t0.Add(3*time.Hour))
	other := later("codex", t0.Add(4*time.Hour))
	ask(asked, librarydomain.QuestionAnswered, t0.Add(2*time.Hour))
	ask(asked, librarydomain.QuestionOpen, t0.Add(3*time.Hour))
	ask(asked, librarydomain.QuestionWithdrawn, t0.Add(4*time.Hour))
	ask(withdrew, librarydomain.QuestionWithdrawn, t0.Add(2*time.Hour))
	ask(other, librarydomain.QuestionOpen, t0.Add(2*time.Hour))
	ask(next.SessionID, librarydomain.QuestionOpen, t0.Add(time.Minute))
	got, err := r.LeftUnread(ctx, next, 50)
	must(t, err)
	at := map[string]time.Time{}
	for _, x := range got.Sessions {
		at[x.ID] = x.AskedAt
		if x.ID == silent && (x.Cwd != "/w/shop" || x.Repo != "shop" || !x.StartedAt.Equal(t0.Add(3*time.Hour))) {
			t.Errorf("the latest session: %+v", x)
		}
	}
	_, known := at[other]
	if len(at) != len(got.Sessions) || known || !at[asked].Equal(t0.Add(3*time.Hour)) || !at[withdrew].IsZero() || !at[silent].IsZero() ||
		!at[next.SessionID].Equal(t0.Add(time.Minute)) {
		t.Fatalf("when each session last asked: %+v", got.Sessions)
	}
	got, err = r.LeftUnread(ctx, next, 2)
	must(t, err)
	ids := []string{}
	for _, x := range got.Sessions {
		ids = append(ids, x.ID)
	}
	slices.Sort(ids)
	if want := slices.Sorted(slices.Values([]string{withdrew, silent})); !slices.Equal(ids, want) || len(got.Waiting) != 0 {
		t.Fatalf("the latest two sessions: %+v", got)
	}
}
