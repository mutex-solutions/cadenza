package sharing

import (
	"context"
	"time"
)

// Keep in sync (R28): the server pushes each new version of an artifact to
// its copies that follow it, without the app.

// SyncEvery is how often the sync worker looks for copies behind their original.
const SyncEvery = 30 * time.Second

// syncBatch is how many copies one pass looks at.
const syncBatch = 500

// SyncDue updates every copy kept in sync whose original has a newer
// version, and returns how many it updated. A copy that fails is logged
// and tried again on the next pass.
func (s *Service) SyncDue(ctx context.Context) (int, error) {
	sent, err := s.d.Store.ListAutoSync(ctx, syncBatch)
	if err != nil {
		return 0, err
	}
	n := 0
	for i := range sent {
		latest, err := s.d.Artifacts.LatestVersion(ctx, sent[i].Owner, sent[i].ArtifactID)
		if err != nil {
			s.log.Warn("keep in sync: reading the original failed", "copy", sent[i].ID, "error", err)
			continue
		}
		if !sent[i].Due(latest) {
			continue
		}
		if err := s.update(ctx, &sent[i]); err != nil {
			s.log.Warn("keep in sync: updating a copy failed", "copy", sent[i].ID, "error", err)
			continue
		}
		n++
	}
	return n, nil
}

// RunSync runs SyncDue every SyncEvery until ctx ends.
func (s *Service) RunSync(ctx context.Context) {
	t := time.NewTicker(SyncEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.SyncDue(ctx); err != nil {
				s.log.Warn("keep in sync failed", "error", err)
			}
		}
	}
}
