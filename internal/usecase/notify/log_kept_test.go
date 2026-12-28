package notify_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
)

// What was sent about no artifact goes with no artifact, so the server
// forgets it by itself: what is over a day old and no longer in the log an
// account reads.
func TestOldSendsAboutNoArtifactAreForgotten(t *testing.T) {
	e, owner, _ := setup(t)
	e.Clock.Advance(30 * time.Minute)
	noErr(t, e.Notify.Tick(ctx))
	for range 130 {
		e.Clock.Advance(time.Second)
		_, err := e.Notify.Test(ctx, owner)
		noErr(t, err)
	}
	count := func() int {
		t.Helper()
		rows, err := e.Store.Notify().ListNotifications(ctx, owner, 1000)
		noErr(t, err)
		for _, r := range rows {
			if r.Kind != notifydomain.KindTest {
				t.Fatalf("an unexpected row %+v", r)
			}
		}
		return len(rows)
	}
	before := count()
	if before <= 100 {
		t.Fatalf("only %d sends were recorded", before)
	}
	e.Clock.Advance(2 * time.Hour)
	noErr(t, e.Notify.Tick(ctx))
	if n := count(); n != before {
		t.Fatalf("%d of %d sends of today are kept", n, before)
	}
	e.Clock.Advance(24 * time.Hour)
	noErr(t, e.Notify.Tick(ctx))
	if n := count(); n != 100 {
		t.Fatalf("%d old sends are kept, want the 100 the log shows", n)
	}
}
