package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Takedowns removes the copy a report was about when an admin closes it
// with "removed" (ADR-0005): the account context's Remover. It needs only
// the store, so the account context can have it before the sharing
// service exists.
type Takedowns struct {
	store Store
	clock kernel.Clock
}

// NewTakedowns returns the remover over the sharing store.
func NewTakedowns(store Store, clock kernel.Clock) *Takedowns {
	return &Takedowns{store: store, clock: clock}
}

// RemoveReported removes the reported copy; its link stops working. One
// already gone counts as removed.
func (t *Takedowns) RemoveReported(ctx context.Context, r account.Report) error {
	c, err := t.store.GetCopy(ctx, r.TargetRef)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	c.Remove(t.clock.Now())
	return t.store.UpdateCopy(ctx, c)
}
