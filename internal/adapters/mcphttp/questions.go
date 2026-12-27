package mcphttp

import (
	"cmp"
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// postPrefix starts a post's id.
const postPrefix = "p_"

func (b *backend) Withdraw(ctx context.Context, ids []string) (any, error) {
	return specmap.Result(specmap.WithdrawOutputToSpec)(b.d.Library.Withdraw(ctx, b.actor(), specmap.WithdrawInputFromSpec(spec.WithdrawInput{IDs: ids})))
}

// waitPost checks the questions the session asked on post id until none is
// open or the deadline passes, again as soon as one of that artifact changes.
// Only the answers it returns are acknowledged: a call that ends before leaves
// them in the inbox. A key that ended during the wait gets none, nor does one
// that is stopped: the owner may have taken back what was read before the nap.
// A delete counts once the owner can hardly undo it (library.DeleteWatch).
// listening ends with the caller; nap sleeps until a question of that artifact
// changes, and false ends the wait.
func (b *backend) waitPost(opening, listening context.Context, id string, deadline time.Time, ready mcptools.Ready, nap func(thread string) (int64, bool)) (any, error) {
	var work tracework.Wait
	defer work.End()
	ctx := opening
	var deleted library.DeleteWatch
	thread := "" // the last known: a read that fails names none
	for gone := 0; ; {
		out, err := b.d.Library.PostAnswers(ctx, b.actor(), id)
		if err != nil {
			if err = b.refused(ctx, &deleted, err, deadline); err != nil {
				return nil, err
			}
		} else if deleted = (library.DeleteWatch{}); out.Status != spec.AnswersOpen || !time.Now().Before(deadline) {
			wire := specmap.PostAnswersToSpec(out)
			if out.Status != spec.AnswersOpen {
				ready(ctx, wire)
			}
			_, err := b.handOver(tracework.WithSpan(listening, ctx), func(ctx context.Context) (bool, error) { return true, b.pickUp(ctx, wire) })
			if gone++; kernel.Is(err, kernel.KindNotFound) && gone < 5 {
				continue // one was taken back just now: read the state again
			}
			return wire, err
		}
		thread = cmp.Or(out.ThreadID, thread)
		work.Pause(opening, "/api/mcp")
		seq, ok := nap(thread)
		ctx = work.Resume(opening, seq)
		if !ok {
			_, err := b.d.Access.Authenticate(ctx, b.key)
			return nil, cmp.Or(err, stopped())
		}
	}
}

// pickUp acknowledges the answers in out, or none when one is gone.
func (b *backend) pickUp(ctx context.Context, out spec.PostAnswers) error {
	ids := mcptools.PickedUp(out)
	if len(ids) == 0 {
		return nil
	}
	if err := b.countWrite(); err != nil {
		return err
	}
	return b.d.Library.PickUp(ctx, b.actor(), ids)
}
