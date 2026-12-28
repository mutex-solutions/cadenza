package sharing

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Keep up to date: the server pushes each new version of an artifact to
// its copies that follow it, without the app.

// SyncEvery is how often the sync worker looks for copies behind their original.
const SyncEvery = 30 * time.Second

// CanvasQuiet is how long a canvas must have had no save and no new version
// before its copies take the latest one: the owner writes in it, and a copy
// shouldn't show half a sentence. Update sends at once.
const CanvasQuiet = 10 * time.Minute

// waitsUntil is when a copy of a canvas in state st may take its latest
// version; zero for anything else.
func waitsUntil(st library.NoteState) time.Time {
	if !st.Canvas {
		return time.Time{}
	}
	return st.ChangedAt.Add(CanvasQuiet)
}

// syncBatch is how many due copies one page looks at.
const syncBatch = 500

// SyncDue updates every copy kept in sync whose original has a newer
// version, and returns how many it updated. It pages through the due copies
// so more than syncBatch of them, or some failing at the front, never starve
// the rest. Unresponsive hosts get a minute to recover.
func (s *Service) SyncDue(ctx context.Context) (int, error) {
	ctx, end := tracework.Start(ctx, "job.sync")
	defer end()
	n := 0
	var after time.Time
	afterID := ""
	for {
		sent, err := s.d.Store.ListAutoSync(ctx, after, afterID, syncBatch)
		if err != nil {
			return n, err
		}
		// The updates below move each copy's UpdatedAt past the page's
		// cursor, so advance it from the rows as listed, not after update.
		var nextAfter time.Time
		var nextID string
		if len(sent) == syncBatch {
			last := sent[len(sent)-1]
			nextAfter, nextID = last.UpdatedAt, last.ID
		}
		n += s.syncPage(ctx, sent)
		if len(sent) < syncBatch {
			return n, nil
		}
		after, afterID = nextAfter, nextID
	}
}

// Keep one host's uploads in order, without making other hosts wait for them.
func (s *Service) syncPage(ctx context.Context, sent []sharingdomain.Sent) int {
	groups := make(map[string][]sharingdomain.Sent)
	for i := range sent {
		id := sent[i].HostID
		groups[id] = append(groups[id], sent[i])
	}
	var wg sync.WaitGroup
	var count atomic.Int64
	slots := make(chan struct{}, 4)
	for host, group := range groups {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			count.Add(int64(s.syncHost(ctx, host, group)))
		})
	}
	wg.Wait()
	return int(count.Load())
}

func (s *Service) syncHost(ctx context.Context, host string, sent []sharingdomain.Sent) int {
	if host != "" && s.looks.silent(host, s.d.Clock.Now()) {
		return 0
	}
	yieldAt := s.d.Clock.Now().Add(SyncEvery)
	n := 0
	for i := range sent {
		if ctx.Err() != nil {
			break
		}
		st, err := s.d.Artifacts.NoteState(ctx, sent[i].Owner, sent[i].ArtifactID)
		if err != nil {
			s.log.WarnContext(ctx, "keep in sync: reading the original failed", "copy", sent[i].ID, "error", err)
			continue
		}
		if !sent[i].Due(st.Latest) || s.d.Clock.Now().Before(waitsUntil(st)) {
			continue
		}
		updated, err := s.syncCopy(ctx, sent[i], st)
		if err != nil {
			s.log.WarnContext(ctx, "keep in sync: updating a copy failed", "copy", sent[i].ID, "error", err)
			now := s.d.Clock.Now()
			if host != "" && updated && ctx.Err() == nil && (kernel.Is(err, kernel.KindUnavailable) || !now.Before(yieldAt)) {
				s.looks.heard(host, false, now)
				break
			}
			continue
		}
		if updated {
			n++
		}
	}
	return n
}

// syncCopy updates a due copy to the version its original had in st, and
// reports whether it did. A canvas may be written in since st was read: the
// copy takes the version that was quiet, never the text now. An Update that
// came first stays. Whether it may still go out is asked after its content is
// read and under the artifact's row, where pauseSync stops it: so what others
// write once they can edit never goes out, though the host is asked later.
func (s *Service) syncCopy(ctx context.Context, listed sharingdomain.Sent, st library.NoteState) (bool, error) {
	version := 0
	if st.Canvas {
		version = st.Latest
	}
	snap, err := s.d.Artifacts.Snapshot(ctx, listed.Owner, listed.ArtifactID, version)
	if err != nil {
		return false, err
	}
	var sent *sharingdomain.Sent
	down := false // an admin closed it: its copies stay as they are
	err = s.tx(ctx, func(r Repo, _ *recorder) error {
		if err := r.HoldArtifact(ctx, listed.Owner, listed.ArtifactID); err != nil {
			return err
		}
		if down, err = r.ArtifactDown(ctx, listed.Owner, listed.ArtifactID); err != nil {
			return err
		}
		sent, err = r.GetSent(ctx, listed.Owner, listed.ID)
		return err
	})
	if err != nil || down || !sent.Due(st.Latest) {
		return false, err
	}
	return true, s.updateTo(ctx, sent, snap, librarydomain.ByServer())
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
				s.log.WarnContext(ctx, "keep in sync failed", "error", err)
			}
		}
	}
}
