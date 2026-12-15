package infrastructure

import (
	"context"
	"log/slog"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// NewBus is the live event bus, numbered on from the change log. This
// process is the only writer and nothing is being written yet, so the log's
// highest number is settled.
func NewBus(ctx context.Context, d *Database, log *slog.Logger) (*eventlog.Bus, error) {
	latest, err := d.Store.Events().MaxSeq(ctx)
	if err != nil {
		return nil, err
	}
	return eventlog.NewBus(latest, eventlog.WithLog(log)), nil
}

// Clock is the wall clock.
func Clock() kernel.Clock { return kernel.SystemClock{} }
