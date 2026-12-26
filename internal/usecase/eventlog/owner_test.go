package eventlog

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A change to an artifact with a hundred people is an event for each of them.
// Whoever follows one account gets its own and is not thrown out by the rest.
func TestOtherPeoplesEventsDontFillAnAccountsStream(t *testing.T) {
	b := NewBus(0)
	mai, all := b.SubscribeTo("mai", 2), b.Subscribe(200)
	defer mai.Close()
	defer all.Close()
	tx := b.Batch()
	for i := range 101 {
		who := kernel.OwnerID("somebody")
		if i == 50 {
			who = "mai"
		}
		if _, err := tx.Append(ctx, number(int64(i+1)), eventlogdomain.Event{Owner: who}); err != nil {
			t.Fatal(err)
		}
	}
	tx.Commit()
	select {
	case <-mai.Lagged:
		t.Fatal("other people's events filled mai's stream")
	default:
	}
	if len(mai.C) != 1 || len(all.C) != 101 {
		t.Fatalf("mai got %d events, want 1; who follows all got %d, want 101", len(mai.C), len(all.C))
	}
	if n := b.Len(); n != 2 {
		t.Fatalf("%d subscriptions, want 2", n)
	}
	mai.Close()
	all.Close()
	if n := b.Len(); n != 0 || len(b.subs) != 0 {
		t.Fatalf("%d subscriptions of %d accounts are left", n, len(b.subs))
	}
}
