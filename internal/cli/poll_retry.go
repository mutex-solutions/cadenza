// How a wait goes on while the server is away or something else answers in its
// place, and when it gives up.

package cli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Retry backoff for a poll that failed with a transient error, such as a
// server restart or a proxy's 502, 503 or 504 meanwhile. An update can take a
// few minutes, so the capped number of failures adds up to about five; after
// that the server counts as unreachable.
const (
	waitRetryInitial = time.Second
	waitRetryMax     = 30 * time.Second
	waitMaxFailures  = 15
)

// foreignLimit is how long a wait asks again while something else answers in
// the server's place: a proxy may do so during a restart, but its sign-in page
// doesn't go away by itself.
const foreignLimit = time.Minute

// undoOffered is how long after hearing of a delete a wait asks once more: by
// then the apps no longer offer Undo.
const undoOffered = 10 * time.Second

// pollRetry tracks consecutive transient failures of one wait loop.
type pollRetry struct {
	delay    time.Duration
	failures int
	foreign  time.Duration // paused since only pages that aren't Cadenza's came
	told     bool
	deleted  bool // the server said so when last asked
}

// fail prints a notice on the first failure and sleeps before the next try.
// A server that takes no more calls for now is asked again when it says, for
// as long as the wait lasts, and one that says the artifact was deleted once
// more, in case the owner undoes it. fail returns the original error when it
// is not transient, or the retry cap or the deadline is reached.
func (r *pollRetry) fail(ctx context.Context, a *App, what string, err error, deadline time.Time, limited bool) error {
	pause, end := r.next(a, err)
	if end != nil {
		return end
	}
	if limited {
		left := time.Until(deadline)
		if left <= 0 {
			return err
		}
		pause = min(pause, left)
	}
	if !r.told {
		r.told = true
		a.notice(fmt.Sprintf("%s failed: %v; retrying", what, err))
	}
	if serr := a.sleep(ctx, pause); serr != nil || (limited && !r.deleted && !time.Now().Before(deadline)) {
		return err
	}
	return nil
}

// next is how long to pause after err, or the error to end with.
func (r *pollRetry) next(a *App, err error) (pause time.Duration, end error) {
	pause = r.delay
	var ke *kernel.Error
	var page *foreignAnswer
	isPage := errors.As(err, &page)
	if !isPage {
		r.foreign = 0
	}
	switch {
	case isPage:
		if r.foreign >= foreignLimit {
			return 0, page.stays()
		}
		r.delay = min(r.delay*2, waitRetryMax)
		pause = a.restartPause(pause)
		r.foreign += pause
	case errors.As(err, &ke) && ke.Kind == kernel.KindRateLimited:
		pause = max(pause, ke.RetryAfter)
	case kernel.Is(err, kernel.KindUnavailable):
		if r.failures++; r.failures >= waitMaxFailures {
			return 0, err
		}
		r.delay = min(r.delay*2, waitRetryMax)
		pause = a.restartPause(pause)
	case kernel.HasReason(err, kernel.ReasonDeleted) && !r.deleted:
		r.deleted = true
		pause = undoOffered
	default:
		return 0, err
	}
	return pause, nil
}

// stays is the error once a wait has seen nothing but such answers for
// foreignLimit.
func (f *foreignAnswer) stays() error {
	return &kernel.Error{Kind: f.err.Kind, Msg: f.err.Msg + ", for more than a minute",
		Fix: "open " + f.server + " in a browser: a proxy's sign-in or error page may stand in front of Cadenza; then run the same command again"}
}

// away reports whether err may be over by itself: the server is away, or
// something else answers in its place.
func away(err error) bool {
	var page *foreignAnswer
	return kernel.Is(err, kernel.KindUnavailable) || errors.As(err, &page)
}

func (r *pollRetry) ok() {
	*r = pollRetry{delay: waitRetryInitial}
}

// untilBack makes a call of a wait that is not held, again while the server is
// away, with the same pauses and limits as the wait itself. Only calls that
// may run twice go through it.
func (a *App) untilBack(ctx context.Context, what string, deadline time.Time, limited bool, call func() error) error {
	retry := pollRetry{delay: waitRetryInitial}
	for {
		err := call()
		if !away(err) {
			return err
		}
		if rerr := retry.fail(ctx, a, what, err, deadline, limited); rerr != nil {
			return rerr
		}
	}
}

// acknowledgeUntilBack makes a pick-up again while the server is away, for as
// long as a wait does: with the same ids it is safe.
func (c *client) acknowledgeUntilBack(ctx context.Context, in spec.AckInput) error {
	return c.a.untilBack(ctx, "picking up the answers", time.Now().Add(c.within), c.within > 0, func() error {
		return c.call(ctx, "responses-ack", nil, nil, in, nil)
	})
}
