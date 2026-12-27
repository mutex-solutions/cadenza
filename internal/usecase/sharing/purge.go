package sharing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A removed copy keeps its row, so its link, its source and its reports still
// find it as removed. What it held goes library.DeleteGrace after the removal,
// or once the last report about it is settled.

// purgeBatch is how many copies one step of a sweep reads.
const purgeBatch = 100

// sweepTime is how long one sweep goes on. On SQLite people's writes wait for
// each purge, so a long backlog is spread over many sweeps.
const sweepTime = time.Minute

// copySweep is one sweep of removed copies.
type copySweep struct {
	*Service
	start  time.Time
	purged int
	unused []string // files the purged copies had, and their owner no longer has
	errs   []error
}

// Sweep deletes the content of the copies that are due, for sweepTime and at
// least one, and returns how many. Each copy has a transaction of its own, so
// other writes get their turn in between and a stop half way loses nothing. A
// copy that can't be purged is left to the next sweep and stops no other.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	ctx, end := tracework.Start(ctx, "job.sweep.sharing")
	defer end()
	w := &copySweep{Service: s, start: s.d.Clock.Now()}
	if err := s.d.Store.ExpireMentions(ctx, w.start.Add(-mentionLife)); err != nil {
		w.errs = append(w.errs, err)
	}
	var after RemovedCopy
	for !w.over() {
		due, err := s.d.Store.RemovedCopies(ctx, w.start.Add(-library.DeleteGrace), after, purgeBatch)
		if err != nil {
			w.errs = append(w.errs, err)
			break
		}
		w.purgeAll(ctx, due)
		if len(due) < purgeBatch {
			break
		}
		after = due[len(due)-1]
	}
	// Together, as one search for uses that are left serves all of them. What
	// storage refuses stays marked, and the library's sweep tries it again.
	if err := s.d.Files.DropUnused(ctx, w.unused); err != nil {
		w.errs = append(w.errs, fmt.Errorf("delete the files of removed copies: %w", err))
	}
	if err := s.d.Store.PurgeOldHandles(ctx, w.start); err != nil {
		w.errs = append(w.errs, err)
	}
	return w.purged, errors.Join(w.errs...)
}

func (w *copySweep) over() bool {
	return w.purged > 0 && w.d.Clock.Now().Sub(w.start) >= sweepTime
}

func (w *copySweep) failed(id string, err error) {
	w.errs = append(w.errs, fmt.Errorf("purge copy %s: %w", id, err))
}

// purgeAll purges the copies account by account: an account's content is
// searched once for the files of all its copies.
func (w *copySweep) purgeAll(ctx context.Context, due []RemovedCopy) {
	byOwner := map[kernel.OwnerID][]RemovedCopy{}
	for _, c := range due {
		byOwner[c.Owner] = append(byOwner[c.Owner], c)
	}
	for owner, copies := range byOwner {
		if w.over() {
			return
		}
		var all []string
		held := map[string][]string{}
		for _, c := range copies {
			sha256s, err := w.d.Store.CopyFiles(ctx, c.ID)
			if err != nil {
				w.failed(c.ID, err)
				continue
			}
			held[c.ID] = sha256s
			all = append(all, sha256s...)
		}
		content, err := w.d.Store.SearchContent(ctx, owner, all)
		if err != nil {
			w.errs = append(w.errs, err)
			continue
		}
		for _, c := range copies {
			if sha256s, ok := held[c.ID]; ok && !w.over() {
				w.purge(ctx, c, sha256s, content)
			}
		}
	}
}

func (w *copySweep) purge(ctx context.Context, c RemovedCopy, sha256s []string, content library.ContentFiles) {
	var unused []string
	err := w.d.Store.InTx(ctx, func(r Repo) error {
		var err error
		unused, err = r.PurgeCopy(ctx, c, sha256s, content)
		return err
	})
	if kernel.Is(err, kernel.KindConflict) {
		w.log.DebugContext(ctx, "purging a removed copy put off", "copy", c.ID, "error", err)
		return
	}
	if err != nil {
		w.failed(c.ID, err)
		return
	}
	w.purged++
	w.unused = append(w.unused, unused...)
}
