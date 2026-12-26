package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/observe"
)

const (
	// usageEvery is how long one reading of the accounts' usage is served.
	usageEvery = time.Minute
	// usageTimeout bounds one reading, well under a scraper's own 10 seconds.
	usageTimeout = 2 * time.Second
)

// usageCache reads what all accounts store at most once every usageEvery,
// failed readings included: no index holds the sizes, so a reading goes
// through the record of every file.
type usageCache struct {
	read func(context.Context) (accounts, bytes int64, err error)
	log  *slog.Logger

	mu              sync.Mutex
	at              time.Time
	accounts, bytes int64
	failing         bool
}

// families are the usage gauges, or none while they can't be read; the log
// says so once, until a reading works again.
func (u *usageCache) families(ctx context.Context) []observe.Family {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.at.IsZero() || time.Since(u.at) >= usageEvery {
		// The reading serves later scrapes too, so it outlives this one's caller.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), usageTimeout)
		defer cancel()
		var err error
		u.accounts, u.bytes, err = u.read(ctx)
		if err != nil && !u.failing {
			u.log.WarnContext(ctx, "reading the accounts' usage for metrics; cadenza_accounts and cadenza_stored_bytes are left out until it works", "error", err)
		}
		u.failing, u.at = err != nil, time.Now()
	}
	if u.failing {
		return nil
	}
	return []observe.Family{
		{Name: "cadenza_accounts", Type: "gauge", Help: "Accounts on this server, read at most once a minute.",
			Samples: []observe.Sample{{Value: float64(u.accounts)}}},
		{Name: "cadenza_stored_bytes", Type: "gauge",
			Help:    "Bytes of files all accounts store, as their storage limits count them, read at most once a minute.",
			Samples: []observe.Sample{{Value: float64(u.bytes)}}},
	}
}
