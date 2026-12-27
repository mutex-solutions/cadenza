// Real command retries include a spread even when a test intercepts the pause.
package cli

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestRestartPausesAreSpread(t *testing.T) {
	a := NewApp("test")
	a.Stderr = io.Discard
	var pause time.Duration
	a.Sleep = func(_ context.Context, d time.Duration) error { pause = d; return nil }
	r := pollRetry{delay: waitRetryInitial}
	if err := r.fail(t.Context(), a, "wait", kernel.Unavailable("away"), time.Time{}, false); err != nil {
		t.Fatal(err)
	}
	if pause <= waitRetryInitial || pause > waitRetryInitial*2 {
		t.Fatalf("restart pause %s, want a spread after one second", pause)
	}
	a.spread = func(time.Duration) time.Duration { return 0 }
	first := a.restartPause(waitRetryMax)
	a.spread = func(n time.Duration) time.Duration { return n - 1 }
	if last := a.restartPause(waitRetryMax); last != waitRetryMax || last <= first {
		t.Fatalf("capped pauses %v and %v", first, last)
	}
}
