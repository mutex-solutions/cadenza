package sharing

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Takedowns shows the admin handling a report the copy it was about, and
// removes that copy when they close the report with "removed": the account
// context's Remover. It needs only the store, so the account context can have
// it before the sharing service exists.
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

// ReportedNow is the reported copy's text as it is now, made as its snapshot
// was, and when its sender last updated it.
func (t *Takedowns) ReportedNow(ctx context.Context, r account.Report) (string, time.Time, error) {
	c, err := t.store.GetCopy(ctx, r.TargetRef)
	if err != nil {
		return "", time.Time{}, err
	}
	if c.Removed() {
		return "", time.Time{}, kernel.NotFound("copy %s was removed", c.ID)
	}
	text := snapshotOf(c.Content)
	// Up to v0.3.3 a snapshot had no line with the version.
	if _, rest, _ := strings.Cut(r.Snapshot, "\n"); !strings.HasPrefix(rest, "Version ") {
		text = strings.Replace(text, fmt.Sprintf("\nVersion %d\n", c.Content.Version), "\n", 1)
	}
	return text, c.UpdatedAt, nil
}
