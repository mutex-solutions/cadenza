package sharing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A removed copy keeps its row, so its link, its source and its reports still
// find it as removed. What it held goes library.DeleteGrace after the removal,
// or once the last report about it is settled.

// purgeBatch is how many copies one step of a sweep reads.
const purgeBatch = 100

// heldFiles is a removed copy, without its content, and the files it holds.
type heldFiles struct {
	copy    Copy
	sha256s []string
}

// Sweep deletes the content of every copy that is due and returns how many
// there were. Each copy has a transaction of its own, so a long backlog never
// holds the database and a stop half way loses nothing. A copy that can't be
// purged ends the sweep after its batch; the next one tries again.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	before := s.d.Clock.Now().Add(-library.DeleteGrace)
	total := 0
	for {
		n, err := s.purgeDue(ctx, before)
		total += n
		if err != nil || n < purgeBatch {
			return total, err
		}
	}
}

func (s *Service) purgeDue(ctx context.Context, before time.Time) (int, error) {
	ids, err := s.d.Store.RemovedCopies(ctx, before, purgeBatch)
	if err != nil {
		return 0, err
	}
	var errs []error
	due := map[kernel.OwnerID][]heldFiles{}
	for _, id := range ids {
		c, err := s.d.Store.GetCopy(ctx, id)
		if err != nil {
			errs = append(errs, fmt.Errorf("purge copy %s: %w", id, err))
			continue
		}
		h := heldFiles{copy: *c, sha256s: hashesOf(copyFiles(c.Content))}
		h.copy.Content = CopyContent{}
		due[c.Owner] = append(due[c.Owner], h)
	}
	purged := 0
	for owner, copies := range due {
		n, err := s.purgeOwner(ctx, owner, copies)
		purged += n
		errs = append(errs, err)
	}
	return purged, errors.Join(errs...)
}

// purgeOwner purges copies of one owner, whose content it searches once for
// all their files.
func (s *Service) purgeOwner(ctx context.Context, owner kernel.OwnerID, copies []heldFiles) (int, error) {
	var all []string
	for i := range copies {
		all = append(all, copies[i].sha256s...)
	}
	content, err := s.d.Store.SearchContent(ctx, owner, all)
	if err != nil {
		return 0, err
	}
	purged := 0
	var errs []error
	for i := range copies {
		var unused []string
		err := s.d.Store.InTx(ctx, func(r Repo) error {
			var err error
			unused, err = r.PurgeCopy(ctx, &copies[i].copy, copies[i].sha256s, content)
			return err
		})
		if kernel.Is(err, kernel.KindConflict) {
			s.log.Debug("purging a removed copy put off", "copy", copies[i].copy.ID, "error", err)
			continue
		}
		if err == nil {
			purged++
			// What storage refuses stays marked, and the library's sweep tries it again.
			err = s.d.Files.DropUnused(ctx, unused)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("purge copy %s: %w", copies[i].copy.ID, err))
		}
	}
	return purged, errors.Join(errs...)
}
