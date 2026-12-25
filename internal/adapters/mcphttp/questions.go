package mcphttp

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// postPrefix starts a post's id.
const postPrefix = "p_"

func (b *backend) Withdraw(ctx context.Context, ids []string) (any, error) {
	return specmap.Result(specmap.WithdrawOutputToSpec)(b.d.Library.Withdraw(ctx, b.actor(), specmap.WithdrawInputFromSpec(spec.WithdrawInput{IDs: ids})))
}

// waitPost checks the questions the session asked on post id until none is
// open or the deadline passes, again as soon as one of that artifact changes.
// Only the answers it returns are acknowledged: a call that ends before leaves
// them in the inbox. A key that ended during the wait gets none. listening ends
// with the caller; nap sleeps until a question of that artifact changes, and
// false ends the wait.
func (b *backend) waitPost(ctx, listening context.Context, id string, deadline time.Time, nap func(thread string) bool) (any, error) {
	for gone := 0; ; {
		out, err := b.d.Library.PostAnswers(ctx, b.actor(), id)
		if err != nil {
			return nil, b.endedOr(ctx, err)
		}
		wire := specmap.PostAnswersToSpec(out)
		if out.Status != spec.AnswersOpen || !time.Now().Before(deadline) {
			_, err := b.handOver(listening, func(ctx context.Context) (bool, error) { return true, b.pickUp(ctx, wire) })
			if gone++; kernel.Is(err, kernel.KindNotFound) && gone < 5 {
				continue // one was taken back just now: read the state again
			}
			return wire, err
		}
		if !nap(out.ThreadID) {
			_, err := b.d.Access.Authenticate(ctx, b.key)
			return wire, err // nobody may be there to read it, so not acknowledged
		}
	}
}

// pickUp acknowledges the answers in out, or none when one is gone.
func (b *backend) pickUp(ctx context.Context, out spec.PostAnswers) error {
	for ids := range slices.Chunk(mcptools.PickedUp(out), mcptools.MaxAckReplies) {
		if err := b.d.Library.AckReplies(ctx, b.actor(), 0, ids); err != nil {
			return err
		}
	}
	return nil
}
