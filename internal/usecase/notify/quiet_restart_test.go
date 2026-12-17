package notify_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
)

// A server that stopped after claiming the held notifications and before
// sending the summary leaves them pending (summarizing). The next process
// must unclaim and send them, not mark them summarized unseen.
func TestQuietHoursCrashAfterClaimSendsOnRestart(t *testing.T) {
	e, owner, _ := quietWithHeld(t, true)
	if n, err := e.Store.Notify().ClaimHeld(ctx, owner); err != nil || n != 2 {
		t.Fatalf("claim held: %d %v", n, err)
	}
	if statuses := logStatuses(t, e, owner); statuses[notifydomain.StatusSummarizing] != 2 {
		t.Fatalf("pending claim: %+v", statuses)
	}
	sender := &tokenSender{}
	svc := quietService(e.Store.Notify(), sender, e.Clock)
	if err := svc.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if got := sender.sent(); len(got) != 1 {
		t.Fatalf("the summary of a pending claim was not sent after restart: %d sends", len(got))
	}
	statuses := logStatuses(t, e, owner)
	if statuses[notifydomain.StatusHeld] != 0 || statuses[notifydomain.StatusSummarizing] != 0 ||
		statuses[notifydomain.StatusSummarized] != 2 {
		t.Fatalf("held rows after restart: %+v", statuses)
	}
}
