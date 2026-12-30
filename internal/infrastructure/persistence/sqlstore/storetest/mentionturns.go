package storetest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// testMentionTurns: every owner's oldest word goes first, from the owner after
// the last one, and the words of people who have to wait are left out.
func testMentionTurns(t *testing.T, s Store) {
	r := s.Sharing()
	owners := []kernel.OwnerID{"o_a", "o_b", "o_c"}
	for _, o := range owners {
		must(t, r.SaveProfile(ctx, handled(o, string(o[2:])+"name")))
	}
	word := func(o kernel.OwnerID, by library.TraceActor, handle string) {
		must(t, s.Library().QueueMention(ctx, library.Mention{Owner: o, ArtifactID: "t_" + string(o), Place: "p", By: by, Handle: handle, Excerpt: "Hi", At: t0}))
	}
	for i := range 100 {
		word("o_a", library.ByPerson("o_x"), fmt.Sprintf("a%d", i))
	}
	word("o_a", library.TraceActor{Kind: librarydomain.ActorAgent, ID: "o_x"}, "agent")
	word("o_b", library.ByPerson("o_b"), "b0")
	word("o_b", library.ByPerson("o_b"), "b1")
	word("o_c", library.ByPerson("o_c"), "c0")
	next := func(turn sharing.MentionTurn, n int) string {
		t.Helper()
		jobs, err := r.PendingMentions(ctx, turn)
		must(t, err)
		if len(jobs) < n {
			t.Fatalf("%d words", len(jobs))
		}
		if len(turn.Waiting) == 0 && len(jobs) != 64 {
			t.Fatalf("a batch of %d", len(jobs))
		}
		var out []string
		for _, j := range jobs[:n] {
			out = append(out, j.Handle)
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		turn sharing.MentionTurn
		want string
	}{
		{sharing.MentionTurn{}, "a0 b0 c0 a1 b1 a2 a3"},
		{sharing.MentionTurn{After: "o_a"}, "b0 c0 a0 b1 a1 a2"},
		{sharing.MentionTurn{After: "o_c"}, "a0 b0 c0 a1"},
		{sharing.MentionTurn{Waiting: []kernel.OwnerID{"o_x"}}, "agent b0 c0 b1"},
		{sharing.MentionTurn{After: "o_a", Waiting: []kernel.OwnerID{"o_x", "o_b"}}, "c0 agent"},
	} {
		if got := next(c.turn, strings.Count(c.want, " ")+1); got != c.want {
			t.Errorf("%+v: %s, want %s", c.turn, got, c.want)
		}
	}
	testMentionsLeftOut(t, s)
	word("o_b", library.ByPerson("o_x"), "b1")
	word("o_b", library.ByPerson("o_b"), "b1")
	jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{Waiting: []kernel.OwnerID{"o_x"}})
	must(t, err)
	last := jobs[len(jobs)-1]
	earlier, err := r.EarlierMentions(ctx, last.Seq)
	must(t, err)
	if last.Handle != "b1" || len(earlier) != 2 || earlier[0].By.ID != "o_b" || earlier[1].By.ID != "o_x" || earlier[1].Seq >= last.Seq {
		t.Errorf("before %+v wait %+v", last, earlier)
	}
}

// testMentionsLeftOut asks for the words without those of agents and people who
// have to wait, and counts what waits for each writer.
func testMentionsLeftOut(t *testing.T, s Store) {
	t.Helper()
	r := s.Sharing()
	if jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{WaitingAgents: []kernel.OwnerID{"o_a"}, Waiting: []kernel.OwnerID{"o_b", "o_x"}}); err != nil || len(jobs) != 1 || jobs[0].Handle != "c0" {
		t.Errorf("without the words of o_a's agents and of two people: %+v %v", jobs, err)
	}
	if jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{WaitingAgents: []kernel.OwnerID{"o_x"}, Waiting: []kernel.OwnerID{"o_x"}}); err != nil || len(jobs) != 4 {
		t.Errorf("the agents of o_x wrote nothing here: %+v %v", jobs, err)
	}
	for o, want := range map[kernel.OwnerID]int{"o_a": 1, "o_b": 2, "o_x": 100} {
		if n, err := s.Library().MentionsWaiting(ctx, o); err != nil || n != want {
			t.Errorf("%d names of %s wait, want %d (%v)", n, o, want, err)
		}
	}
	if ok, err := r.ClaimMention(ctx, firstOf(t, r, "o_c")); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if n, err := s.Library().MentionsWaiting(ctx, "o_c"); err != nil || n != 0 {
		t.Errorf("a name looked up still waits: %d %v", n, err)
	}
}

// firstOf is the oldest word that waits for owner.
func firstOf(t *testing.T, r sharing.Repo, owner kernel.OwnerID) int64 {
	t.Helper()
	jobs, err := r.PendingMentions(ctx, sharing.MentionTurn{})
	must(t, err)
	for _, j := range jobs {
		if j.Owner == owner {
			return j.Seq
		}
	}
	t.Fatalf("no word waits for %s", owner)
	return 0
}
