package storetest

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// toldOf appends a change to the owner's artifact and returns the rows written
// for other people.
func toldOf(t *testing.T, s Store, id string) []eventlogdomain.Event {
	t.Helper()
	e := eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventPostAdded, ThreadID: id, RefID: "p_1", SessionID: "s_1", At: t0}
	member, ok := e.ForMembers()
	if !ok {
		t.Fatal("a new version is for everybody on the artifact")
	}
	all, err := s.Library().AppendEventForAll(ctx, e, member)
	must(t, err)
	if first := all[0]; first.Owner != owner || first.Seq == 0 || first.SessionID != "s_1" {
		t.Fatalf("the owner's own row comes first: %+v", first)
	}
	return all[1:]
}

// toldIf checks that a change writes a row for the artifact's one person when
// they are in, and none when not.
func toldIf(t *testing.T, s Store, when, id string, in bool) {
	t.Helper()
	if n := len(toldOf(t, s, id)); n != 1 && in || n != 0 && !in {
		t.Errorf("%s: in %v, and a change writes %d rows for them", when, in, n)
	}
}

// Everybody on the artifact gets a row in their own log, numbered like any
// other, and what is returned is what is stored.
func testOriginalEvents(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Plan", false).thread
	other := newAgentWork(t, s, "Other", false).thread
	const people = 20
	for i := range people {
		who := kernel.OwnerID(fmt.Sprintf("o_p%02d", i))
		must(t, s.Account().CreateAccount(ctx, &account.Account{ID: who, Email: string(who) + "@example.com", Role: account.RoleMember, CreatedAt: t0}))
		must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, id, who)))
	}
	must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, other, guest)))
	rows := toldOf(t, s, id)
	if len(rows) != people {
		t.Fatalf("%d rows for %d people", len(rows), people)
	}
	for i, e := range rows {
		if i > 0 && e.Seq <= rows[i-1].Seq {
			t.Fatalf("not in order: %d after %d", e.Seq, rows[i-1].Seq)
		}
		kept, err := s.Events().ListEvents(ctx, e.Owner, 0, 10)
		must(t, err)
		if len(kept) != 1 || kept[0].Seq != e.Seq || kept[0].Kind != eventlogdomain.EventPostAdded || kept[0].ThreadID != id ||
			kept[0].RefID != "p_1" || kept[0].SessionID != "" || !kept[0].At.Equal(t0) {
			t.Fatalf("%s has %+v, want %+v", e.Owner, kept, e)
		}
	}
	if kept, err := s.Events().ListEvents(ctx, guest, 0, 10); err != nil || len(kept) != 0 {
		t.Fatalf("somebody on another artifact got %+v, %v", kept, err)
	}
	testHeldOfOthers(t, s, id)
}

// testHeldOfOthers: what quiet hours hold back about other people's artifacts
// is dropped if access ends; what is about one's own stays, also when
// it was deleted.
func testHeldOfOthers(t *testing.T, s Store, theirs string) {
	t.Helper()
	const person = kernel.OwnerID("o_p00")
	hold := func(of kernel.OwnerID, thread string) {
		must(t, s.Notify().CreateNotification(ctx, &notifydomain.Entry{ID: kernel.NewID("n"), Owner: of, ThreadID: thread, Status: notifydomain.StatusHeld, CreatedAt: t0}))
	}
	hold(person, theirs)
	hold(person, theirs)
	hold(person, "")
	hold(owner, theirs)
	mine := newAgentWork(t, s, "Gone", false).thread
	hold(owner, mine)
	must(t, libraryOver(s.Library()).Delete(ctx, owner, mine))
	for _, who := range []kernel.OwnerID{owner, person} {
		_, err := s.Notify().ClaimHeld(ctx, who)
		must(t, err)
		if n, err := s.Notify().DropClosedClaimed(ctx, who); err != nil || n != 0 {
			t.Fatalf("lost own or open notifications: %d %v", n, err)
		}
	}
	must(t, s.Sharing().AddBlock(ctx, owner, person, t0))
	if n, err := s.Notify().DropClosedClaimed(ctx, person); err != nil || n != 2 {
		t.Fatalf("dropped %d after block: %v", n, err)
	}
	must(t, s.Notify().UnclaimHeld(ctx, owner))
	must(t, s.Notify().UnclaimHeld(ctx, person))
	for who, want := range map[kernel.OwnerID]int{person: 1, owner: 2} {
		if n, err := s.Notify().CountHeld(ctx, who); err != nil || n != want {
			t.Fatalf("%s still has %d held, want %d: %v", who, n, want, err)
		}
	}
	if rowOf(t, s, theirs, person).State != librarydomain.ShareIn {
		t.Fatal("they are still on the artifact")
	}
}

// Each condition tested by OriginalReach must also apply to a summary.
func summaryReach(t *testing.T, s Store, when, id string, in bool) {
	t.Helper()
	r := s.Notify()
	must(t, r.CreateNotification(ctx, &notifydomain.Entry{ID: kernel.NewID("n"), Owner: guest, ThreadID: id, Status: notifydomain.StatusHeld, CreatedAt: t0}))
	_, err := r.ClaimHeld(ctx, guest)
	must(t, err)
	n, err := r.DropClosedClaimed(ctx, guest)
	must(t, err)
	if (n == 0) != in {
		t.Errorf("%s: dropped %d from summary, access %t", when, n, in)
	}
	_, err = r.DeliverHeld(ctx, guest)
	must(t, err)
	_, err = r.FinishHeld(ctx, guest)
	must(t, err)
}
