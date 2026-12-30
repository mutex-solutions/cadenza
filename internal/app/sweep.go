// The hourly housekeeping: what is past its time, and what deleted accounts
// left behind.

package app

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// sweep deletes archived artifacts past retention and removes deleted
// artifacts and the content of removed copies for good after their grace
// period, and upload grants nobody can use any more, every hour. When keys
// are off it also deletes their old history instead of the minute job.
func (s *Server) sweep(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		s.removeLeftBehind(ctx) // before the sweep, which deletes the bytes
		if res, err := s.library.Sweep(ctx); err != nil {
			s.log.Warn("deletion sweep failed", "error", err)
		} else if res.Expired > 0 || res.Purged > 0 {
			s.log.Info("deletion sweep", "archived_deleted", res.Expired, "purged", res.Purged)
		}
		if n, err := s.sharing.Sweep(ctx); err != nil {
			s.log.Warn("deleting the content of removed copies failed", "error", err)
		} else if n > 0 {
			s.log.Info("deleted the content of removed copies", "copies", n)
		}
		if n, err := s.store.Files().DropUploadGrants(ctx, time.Now().Add(-files.UploadAccountingTime)); err != nil {
			s.log.Warn("deleting expired upload grants failed", "error", err)
		} else if n > 0 {
			s.log.Info("deleted expired upload grants", "count", n)
		}
		if !s.cfg.AgentKeys && s.keys.PurgeHistory != nil {
			s.purgeKeysOnce(ctx, s.keys.PurgeHistory)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// removeLeftBehind deletes some of what a change on its way stored for an
// account after its deletion, every hour. The log says how much, not whose.
func (s *Server) removeLeftBehind(ctx context.Context) {
	res, err := s.store.LeftBehind().Run(ctx)
	if err != nil && ctx.Err() == nil {
		s.log.Warn("deleting what deleted accounts left behind failed", "error", err)
	}
	if res.Rows > 0 {
		s.log.Info("deleted what deleted accounts left behind", "accounts", res.Accounts-res.Kept, "rows", res.Rows, "files", res.Files, "accounts_kept", res.Kept)
	}
}
