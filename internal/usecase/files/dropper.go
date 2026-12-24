package files

import (
	"context"
	"errors"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Dropper removes stored bytes no owner keeps a record of any more. Uploads,
// imports and sweeps share one Dropper so a sweep never deletes bytes while
// another operation is recording its holder.
type Dropper struct {
	repo  Repo
	blobs BlobStore
	locks shaLocks
}

// NewDropper returns a dropper over a file repo and blob store.
func NewDropper(repo Repo, blobs BlobStore) *Dropper {
	return &Dropper{repo: repo, blobs: blobs}
}

// Lock locks sha's stripe and returns its unlock.
func (d *Dropper) Lock(sha string) func() { return d.locks.lock(sha) }

// LockFiles locks the stripe of every distinct sha in sha256s once, in
// stripe order so operations sharing hashes or stripes cannot deadlock, and
// returns its unlock.
func (d *Dropper) LockFiles(sha256s []string) func() {
	return d.locks.lockAll(sha256s)
}

// DropUnused marks every unused file before deleting any bytes, so the sweep
// can resume the work if the process stops while waiting for storage. A storage
// timeout leaves the remaining files for the sweep.
func (d *Dropper) DropUnused(ctx context.Context, sha256s []string) error {
	var errs []error
	pending := make([]string, 0, len(sha256s))
	for _, sha := range sha256s {
		marked, err := d.markUnused(ctx, sha)
		if err != nil {
			errs = append(errs, err)
		}
		if marked {
			pending = append(pending, sha)
		}
		if ctx.Err() != nil {
			return errors.Join(errs...)
		}
	}
	for _, sha := range pending {
		err := d.dropIfUnused(ctx, sha)
		if err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
			break
		}
	}
	return errors.Join(errs...)
}

func (d *Dropper) markUnused(ctx context.Context, sha string) (bool, error) {
	defer d.locks.lock(sha)()
	n, err := d.repo.FileHolders(ctx, sha)
	if err != nil || n > 0 {
		return false, err
	}
	err = d.repo.MarkDeletion(ctx, sha)
	return err == nil, err
}

// dropIfUnused holds sha's lock so no upload or import records the bytes
// between the holder check and the delete. The mark of a file that is in use
// again stays: it may come from a delete that is still to be carried out, and
// makes every new use look for the bytes.
func (d *Dropper) dropIfUnused(ctx context.Context, sha string) error {
	defer d.locks.lock(sha)()
	n, err := d.repo.FileHolders(ctx, sha)
	if err != nil || n > 0 {
		return err
	}
	return d.delete(ctx, sha)
}

// delete deletes the file's bytes, marked as pending until storage confirms
// it. The caller holds sha's lock.
func (d *Dropper) delete(ctx context.Context, sha string) error {
	if err := d.repo.MarkDeletion(ctx, sha); err != nil {
		return err
	}
	if err := d.blobs.Delete(ctx, sha); err != nil {
		return err
	}
	return d.repo.ClearDeletion(ctx, sha)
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
