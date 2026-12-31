package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestEmptyAcknowledgementNeedsNoTransaction(t *testing.T) {
	f := setup(t)
	calls := 0
	lib := library.NewService(library.Deps{
		Store: countingStore{f.Store.Library(), &calls}, Clock: f.Clock, Publisher: f.Bus,
	})
	mustOK(t, lib.Acknowledge(ctx, f.a, library.AckInput{}))
	if calls != 0 {
		t.Fatalf("empty acknowledgement ran %d transactions, want none", calls)
	}
}
