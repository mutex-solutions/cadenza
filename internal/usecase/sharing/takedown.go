package sharing

import (
	"context"
	"regexp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Takedowns removes the copy a report was about when an admin closes it
// with "removed": the account context's Remover. It needs only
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
	return t.store.RemoveCopy(ctx, c.ID, t.clock.Now())
}

// versioned matches a snapshot that names its version. Reports from v0.3.3 and
// before don't, and are compared without it.
var versioned = regexp.MustCompile(`(?s)^.*?\nVersion [0-9]+\n\n`)

// ReportedNow is what a report about the same copy would show now: the
// admin handling an older report learns from it that the copy has changed.
func (t *Takedowns) ReportedNow(ctx context.Context, r account.Report) (string, error) {
	c, err := t.store.GetCopy(ctx, r.TargetRef)
	if err != nil {
		return "", err
	}
	if c.RemovedAt != nil {
		return "", kernel.NotFound("copy %s is no longer shared", c.ID)
	}
	if !versioned.MatchString(r.Snapshot) {
		return c.Content.Title + "\n\n" + textOf(c.Content), nil
	}
	return snapshotOf(c.Content), nil
}
