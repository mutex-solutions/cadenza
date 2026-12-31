package files

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Dropper removes stored bytes nothing uses any more. Uploads,
// imports and sweeps share one Dropper so a sweep never deletes bytes while
// another operation is recording its holder.
type Dropper struct {
	repo  Repo
	blobs BlobStore
	locks shaLocks
	// rooms has a lock per owner, see LockRoom.
	rooms ownerLocks
	// Grant issuance and deletion meet here, after any stripe and room locks.
	// Neither takes another lock while holding this one.
	grants ownerLocks
	// Each pin count is guarded by the corresponding stripe.
	pins [shaStripeCount]int
	// imports counts the imports that held LockFiles and ended.
	imports atomic.Uint64
	clock   kernel.Clock
	started time.Time
	// late is, for each file this process marked, until when a delete sent
	// earlier may still be carried out (hash -> time.Time).
	late sync.Map
}

// NewDropper returns a dropper over a file repo and blob store.
func NewDropper(repo Repo, blobs BlobStore) *Dropper {
	d := &Dropper{repo: repo, blobs: blobs}
	d.useClock(kernel.SystemClock{})
	return d
}

func (d *Dropper) useClock(c kernel.Clock) { d.clock, d.started = c, c.Now() }

// Lock locks sha's stripe and returns its unlock.
func (d *Dropper) Lock(sha string) func() { return d.locks.lock(sha) }

// LockRoom keeps what the owner stores as it is until its unlock: files are
// checked against the storage limit and recorded under it, so two callers
// can't both take the last room. It is taken after the file locks and before
// a transaction, never the other way round.
func (d *Dropper) LockRoom(owner kernel.OwnerID) func() { return d.rooms.lock(string(owner)) }

// LockFiles pins the stripes against deletion until the import commits or
// fails. Take one stripe at a time to wait out any delete already under way,
// without holding upload locks while the import writes to storage.
func (d *Dropper) LockFiles(sha256s []string) func() {
	stripes := d.locks.indices(sha256s)
	pin := func(delta int) {
		for _, i := range stripes {
			d.locks.stripes[i].Lock()
			d.pins[i] += delta
			d.locks.stripes[i].Unlock()
		}
	}
	pin(1)
	return func() {
		d.imports.Add(1)
		pin(-1)
	}
}

// DropUnused deletes the bytes of the files nothing uses any more. A storage
// timeout leaves the remaining files for the sweep.
func (d *Dropper) DropUnused(ctx context.Context, sha256s []string) error {
	var errs []error
	err := d.DropEach(ctx, sha256s, func(_ string, err error) bool {
		errs = append(errs, err)
		return !errors.Is(err, context.DeadlineExceeded)
	})
	return errors.Join(append(errs, err)...)
}

// DropWritten also leaves deferred deletions for the sweep.
func (d *Dropper) DropWritten(ctx context.Context, sha256s []string) error {
	return d.DropUnused(ctx, sha256s)
}

// DropEach deletes the bytes of each file that no account has on record and
// nothing stored names, whoever's it is. It calls tried for every file it
// could decide on or failed at, and stops when tried returns false or ctx ends.
// The error is that of the search for names: then it deleted nothing, and the
// files tried wasn't called for stay marked.
//
// It marks every file without a record before deleting any bytes, so the sweep
// can resume the work if the process stops while waiting for storage. One
// search serves all files, because it reads everything stored.
func (d *Dropper) DropEach(ctx context.Context, sha256s []string, tried func(sha256 string, err error) (goOn bool)) error {
	next := func(sha string, err error) bool { return tried(sha, err) && ctx.Err() == nil }
	pending, goOn := d.markEach(ctx, sha256s, next)
	if !goOn || len(pending) == 0 {
		return nil
	}
	imports := d.imports.Load()
	named, err := d.repo.FilesNamed(ctx, pending)
	if err != nil {
		return err
	}
	for _, sha := range pending {
		var dropErr error
		if named[sha] {
			dropErr = d.keepNamed(ctx, sha)
		} else {
			dropErr = d.dropIfUnused(ctx, sha, imports)
		}
		if !next(sha, dropErr) {
			break
		}
	}
	return nil
}

// markEach marks every file without a record and returns them. It calls next
// for the others and stops, with goOn false, when that returns false.
func (d *Dropper) markEach(ctx context.Context, sha256s []string, next func(sha256 string, err error) bool) (pending []string, goOn bool) {
	for _, sha := range sha256s {
		marked, err := d.markUnused(ctx, sha)
		if marked {
			pending = append(pending, sha)
		} else if !next(sha, err) {
			return nil, false
		}
	}
	return pending, true
}

func (d *Dropper) markUnused(ctx context.Context, sha string) (bool, error) {
	defer d.locks.lock(sha)()
	n, err := d.repo.FileHolders(ctx, sha)
	if err != nil || n > 0 {
		return false, err
	}
	err = d.mark(ctx, sha)
	return err == nil, err
}

// keepNamed takes back the mark of a file that something stored names, so
// that after a restart nobody waits for a delete that was never sent. The mark
// stays while a delete sent earlier may still be carried out, and for a file
// in use again (see dropIfUnused). Once nothing names the file any more, it is
// a leftover like any other (Leftovers).
func (d *Dropper) keepNamed(ctx context.Context, sha string) error {
	defer d.locks.lock(sha)()
	return d.takeBackMark(ctx, sha)
}

// takeBackMark is keepNamed under sha's lock.
func (d *Dropper) takeBackMark(ctx context.Context, sha string) error {
	if until, err := d.lateUntil(ctx, sha); err != nil || d.clock.Now().Before(until) {
		return err
	}
	if n, err := d.repo.FileHolders(ctx, sha); err != nil || n > 0 {
		return err
	}
	return d.unmark(ctx, sha)
}

// dropIfUnused holds sha's lock so no upload or import records the bytes
// between the holder check and the delete. Whatever attaches a file records it
// first, so the check sees each use made since the search. Only an import stores
// attachments without a record, so after one that ended since the search the
// file waits, marked, for the next sweep. Words written since that only spell
// the hash don't count: nobody can open a file by them. The mark of a file that
// is in use again stays: it may come from a delete that is still to be carried
// out, and makes every new use look for the bytes.
func (d *Dropper) dropIfUnused(ctx context.Context, sha string, imports uint64) error {
	defer d.locks.lock(sha)()
	if d.imports.Load() != imports {
		return nil
	}
	return d.dropUnheld(ctx, sha, true)
}

// dropUnheld runs under the stripe lock, including for a write being rolled back.
func (d *Dropper) dropUnheld(ctx context.Context, sha string, keepUpload bool) error {
	n, err := d.repo.FileHolders(ctx, sha)
	if err != nil || n > 0 {
		return err
	}
	if err := d.mark(ctx, sha); err != nil {
		return err
	}
	// A generated file can reach here without a prior mark. A pin
	// delays its deletion, not the mark the sweep needs to find it.
	if d.pins[d.locks.stripe(sha)] != 0 {
		return nil
	}
	if keepUpload {
		defer d.grants.lock(sha)()
		open, err := d.repo.UploadOpen(ctx, sha, d.clock.Now().Add(-UploadGrantTTL))
		if err != nil {
			return err
		}
		if open {
			// An unused link doesn't own bytes we wrote. Leave the mark
			// until the upload arrives or its grant expires.
			_, proof, _, err := d.blobs.UploadProof(ctx, sha)
			if err != nil || proof == "" {
				return err
			}
			return d.takeBackMark(ctx, sha)
		}
	}
	if err := d.blobs.Delete(ctx, sha); err != nil {
		if after := d.mayLand(err); after > 0 {
			d.late.Store(sha, d.clock.Now().Add(after))
		}
		return err
	}
	if until, err := d.lateUntil(ctx, sha); err != nil || d.clock.Now().Before(until) {
		return err // the next sweep deletes it again and clears the mark
	}
	return d.unmark(ctx, sha)
}

func (d *Dropper) unmark(ctx context.Context, sha string) error {
	if err := d.repo.ClearDeletion(ctx, sha); err != nil {
		return err
	}
	d.late.Delete(sha)
	return nil
}

func (d *Dropper) mark(ctx context.Context, sha string) error {
	until, err := d.lateUntil(ctx, sha)
	if err != nil {
		return err
	}
	if err := d.repo.MarkDeletion(ctx, sha); err != nil {
		return err
	}
	d.late.Store(sha, until)
	return nil
}

func (d *Dropper) mayLand(err error) time.Duration {
	if l, ok := d.blobs.(LateDeleter); ok {
		return l.DeleteMayLand(err)
	}
	return 0
}

// lateUntil is until when a delete of sha sent earlier may still be carried
// out. When the process that left a mark sent its delete isn't known, only
// that it was before this one started.
func (d *Dropper) lateUntil(ctx context.Context, sha string) (time.Time, error) {
	if until, ok := d.late.Load(sha); ok {
		return until.(time.Time), nil
	}
	until := d.started.Add(d.mayLand(nil))
	if !d.clock.Now().Before(until) {
		return time.Time{}, nil
	}
	if marked, err := d.repo.DeletionPending(ctx, sha); err != nil || !marked {
		return time.Time{}, err
	}
	return until, nil
}

// Settled refuses files for now that a delete sent earlier may still take away
// after they are stored again. A file somebody has on record was settled then.
// The caller holds the files' locks (Lock or LockFiles) until they are recorded.
func (d *Dropper) Settled(ctx context.Context, sha256s ...string) error {
	for _, sha := range sha256s {
		until, err := d.lateUntil(ctx, sha)
		if err != nil {
			return err
		}
		left := until.Sub(d.clock.Now())
		if left <= 0 {
			continue
		}
		if n, err := d.repo.FileHolders(ctx, sha); err != nil || n > 0 {
			if err != nil {
				return err
			}
			continue
		}
		return kernel.Unavailable("file storage can't take file %s yet", sha[:12]).
			WithFix("try again in %d minutes", int(left/time.Minute)+1)
	}
	return nil
}

// hasBytes reports whether the bytes of a file on record are there. The record
// is trusted, except after a delete storage didn't confirm: storage may have
// carried it out later, when the file was in use again.
func (s *Service) hasBytes(ctx context.Context, sha256 string) (bool, error) {
	pending, err := s.repo.DeletionPending(ctx, sha256)
	if err != nil || !pending {
		return err == nil, err
	}
	_, exists, err := s.blobs.Stat(ctx, sha256)
	if err != nil {
		return false, kernel.Unavailable("file storage is not reachable")
	}
	return exists, nil
}

// DropUnused deletes the bytes of each file nothing uses any more. A purge
// forgets the owner's record first, in its transaction; a file another owner
// still has, or anything stored still names, stays.
func (s *Service) DropUnused(ctx context.Context, sha256s []string) error {
	return s.dropper.DropUnused(ctx, sha256s)
}

// DropWritten is DropUnused for bytes the server wrote for something that then
// failed: a file somebody has an open upload of stays too.
func (s *Service) DropWritten(ctx context.Context, sha256s []string) error {
	return s.dropper.DropWritten(ctx, sha256s)
}

// DropEach is DropUnused that reports each file to tried and stops when it
// returns false.
func (s *Service) DropEach(ctx context.Context, sha256s []string, tried func(sha256 string, err error) (goOn bool)) error {
	return s.dropper.DropEach(ctx, sha256s, tried)
}
