package sharing

import (
	"context"
	"slices"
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

// syncBatch is how many due copies of a lane are read at once.
const syncBatch = 500

// autoCopyTime is how long an automatic update may take to send files: two
// minutes, and their bytes at 50 KiB a second, up to fifteen minutes.
func autoCopyTime(files []FileSource) time.Duration {
	const perSecond = 50 << 10
	var bytes int64
	for i := range files {
		bytes += files[i].Ref.Size
	}
	return min(15*time.Minute, 2*time.Minute+time.Duration(bytes/perSecond)*time.Second)
}

// SyncDue updates the copies kept in sync whose original has a newer version,
// and returns how many it updated. Each lane with due copies gets one turn, in
// the order of syncTurns. A pass lasts at most SyncEvery: a copy still under
// way then goes on until its own deadline, and lanes that had no turn come
// first in the next pass. Unresponsive hosts get a minute to recover.
func (s *Service) SyncDue(ctx context.Context) (int, error) {
	ctx, end := tracework.Start(ctx, "job.sync")
	defer end()
	due, err := s.d.Store.ListSyncLanes(ctx)
	if err != nil {
		return 0, err
	}
	waiting := s.turns.order(due)
	now := s.d.Clock.Now()
	waiting = slices.DeleteFunc(waiting, func(l SyncLane) bool { return l.HostID != "" && s.looks.silent(l.HostID, now) })
	over := time.NewTimer(SyncEvery)
	defer over.Stop()
	updated := make(chan int, len(waiting)) // room for every turn: some outlast the pass
	n, open := 0, 0
	for {
		for {
			i := s.turns.next(waiting)
			if i < 0 {
				break
			}
			lane := waiting[i]
			waiting = slices.Delete(waiting, i, i+1)
			open++
			s.turns.run(lane, func() int { return s.syncTurn(ctx, lane) }, updated)
		}
		if open == 0 {
			return n, nil
		}
		select {
		case k := <-updated:
			n += k
			open--
		case <-over.C:
			return n, nil
		case <-ctx.Done():
			return n, ctx.Err()
		}
	}
}

// syncTurn updates a lane's due copies one after another, from where its last
// turn stopped, and returns how many it updated. The turn ends when SyncEvery
// has passed, or when its host has to rest.
func (s *Service) syncTurn(ctx context.Context, lane SyncLane) int {
	yieldAt := s.d.Clock.Now().Add(SyncEvery)
	at := s.turns.place(lane)
	n := 0
	for first := true; ; first = false {
		sent, err := s.d.Store.ListAutoSync(ctx, lane, at.updated, at.id, syncBatch)
		if err != nil {
			s.log.WarnContext(ctx, "keep in sync: listing copies failed", "error", err)
			return n
		}
		if len(sent) == 0 && first && at != (syncPlace{}) {
			at = syncPlace{} // the last turn stopped at the end
			continue
		}
		for i := range sent {
			// An update moves the copy's UpdatedAt, so the place is the one listed.
			at = syncPlace{sent[i].UpdatedAt, sent[i].ID}
			updated, rest := s.syncOne(ctx, sent[i], yieldAt)
			if updated {
				n++
			}
			if rest || ctx.Err() != nil || !s.d.Clock.Now().Before(yieldAt) {
				s.turns.stopped(lane, at)
				return n
			}
		}
		if len(sent) < syncBatch {
			s.turns.stopped(lane, syncPlace{})
			return n
		}
	}
}

// syncOne updates one copy if it is due, and reports whether it did and
// whether its host has to rest: it didn't answer, or failed slowly.
func (s *Service) syncOne(ctx context.Context, sent sharingdomain.Sent, yieldAt time.Time) (updated, rest bool) {
	st, err := s.d.Artifacts.NoteState(ctx, sent.Owner, sent.ArtifactID)
	if err != nil {
		s.log.WarnContext(ctx, "keep in sync: reading the original failed", "copy", sent.ID, "error", err)
		return false, false
	}
	if !sent.Due(st.Latest) || s.d.Clock.Now().Before(waitsUntil(st)) {
		return false, false
	}
	tried, err := s.syncCopy(ctx, sent, st)
	if err == nil {
		return tried, false
	}
	s.log.WarnContext(ctx, "keep in sync: updating a copy failed", "copy", sent.ID, "error", err)
	now := s.d.Clock.Now()
	if sent.HostID == "" || !tried || ctx.Err() != nil || kernel.DatabaseAway(err) || !kernel.Is(err, kernel.KindUnavailable) && now.Before(yieldAt) {
		return false, false
	}
	s.looks.heard(sent.HostID, false, now)
	return false, true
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
	// Scheduled updates have their own turns, apart from actions and page checks.
	ctx = context.WithValue(ctx, actionKey{}, &sourceAction{service: s, owner: listed.Owner, scheduled: true})
	return true, s.updateTo(ctx, sent, snap, librarydomain.ByServer())
}

// RunSync runs SyncDue every SyncEvery until ctx ends, and returns when no
// update is under way any more.
func (s *Service) RunSync(ctx context.Context) {
	defer s.turns.wait()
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
