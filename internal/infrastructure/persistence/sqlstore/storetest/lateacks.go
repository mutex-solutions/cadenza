package storetest

// Acknowledgements that are on their way when the agent's session ends.

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// AcksOfAnEndedSession checks that what an agent was acknowledging when its
// session was revoked, its machine removed or its account deleted is refused,
// and leaves no place in an inbox.
func AcksOfAnEndedSession(t *testing.T, open func(t *testing.T) Store, meet Meet) {
	acks := map[string]func(*library.Service, library.Actor) error{
		"up to a place": func(lib *library.Service, a library.Actor) error { return lib.AckReplies(ctx, a, 7, nil) },
		"a pick-up":     func(lib *library.Service, a library.Actor) error { return lib.PickUp(ctx, a, nil) },
	}
	for how, end := range sessionEnds {
		for what, ack := range acks {
			t.Run(how+"/"+what, func(t *testing.T) {
				s := open(t)
				haveAccount(s, owner)
				w := newAgentWork(t, s, "Plan", false)
				var ended func() error
				held := &onItsWay{Store: s.Library(), then: func() { ended = meet(t, s, func() error { return end(s, w) }) }}
				err := ack(libraryWith(held, newRaceServices(s)), w.a)
				if ended == nil {
					t.Fatalf("it never reached its transaction: %v", err)
				}
				must(t, ended())
				if !refusedAs(err, []kernel.Kind{kernel.KindUnauthorized}) {
					t.Errorf("the acknowledgement: %v; want it refused", err)
				}
				if at, err := s.Library().GetCursor(ctx, w.a.SessionID); err != nil || at != 0 {
					t.Errorf("the ended session's inbox goes on at %d, %v; want nothing stored", at, err)
				}
			})
		}
	}
}

// The place in an inbox goes when its session is gone, a few in each run; one
// of a session that is there stays.
func testLeftBehindCursors(t *testing.T, s Store) {
	_, living := seed(t, s)
	gone := []string{"s_0", "s_1", "s_2", "s_y", "s_z"}
	for _, id := range append(gone, living) {
		must(t, s.Library().SetCursor(ctx, id, 7))
	}
	l := s.LeftBehind()
	l.Limits = sqlstore.LeftBehindLimits{Lines: 500, Rows: 2, Steps: 1}
	deleted := 0
	for range 8 {
		res, err := l.Run(ctx)
		if must(t, err); res.Rows > 2 || res.Accounts != 0 {
			t.Errorf("a run deleted %+v, want 2 rows at the most and no account", res)
		}
		deleted += res.Rows
	}
	if deleted != len(gone) {
		t.Errorf("the runs say they deleted %d rows, want %d", deleted, len(gone))
	}
	for _, id := range gone {
		if at, err := s.Library().GetCursor(ctx, id); err != nil || at != 0 {
			t.Errorf("%s is still at %d, %v", id, at, err)
		}
	}
	if at, err := s.Library().GetCursor(ctx, living); err != nil || at != 7 {
		t.Errorf("the living session is at %d, %v; want 7", at, err)
	}
}
