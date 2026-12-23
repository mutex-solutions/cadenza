package files

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Dropper removes stored bytes nothing holds any more: no owner keeps a
// record of the file and no upload of it can still be confirmed. Uploads,
// imports and sweeps share one Dropper so a sweep never deletes bytes while
// another operation is recording its holder.
type Dropper struct {
	repo  Repo
	blobs BlobStore
	clock kernel.Clock
	locks shaLocks
}

// NewDropper returns a dropper over a file repo and blob store.
func NewDropper(repo Repo, blobs BlobStore, clock kernel.Clock) *Dropper {
	return &Dropper{repo: repo, blobs: blobs, clock: clock}
}

// Lock locks sha's stripe and returns its unlock.
func (d *Dropper) Lock(sha string) func() { return d.locks.lock(sha) }

// LockFiles locks the stripe of every distinct sha in sha256s once, in
// stripe order so operations sharing hashes or stripes cannot deadlock, and
// returns its unlock.
func (d *Dropper) LockFiles(sha256s []string) func() {
	return d.locks.lockAll(sha256s)
}

// Expect notes that bytes are about to be written under sha256 and no record
// holds them yet, so a sweep deletes them if none ever does. The caller holds
// the file's lock until the record is in.
func (d *Dropper) Expect(ctx context.Context, sha256 string) error {
	return d.repo.AddPendingFile(ctx, sha256)
}

// DropUnused deletes the bytes of each file nothing holds any more, and
// settles its pending deletion: the note goes once storage accepted the
// delete or something holds the file, and stays for the next sweep otherwise.
func (d *Dropper) DropUnused(ctx context.Context, sha256s []string) error {
	for _, sha := range sha256s {
		if err := d.dropIfUnused(ctx, sha); err != nil {
			return err
		}
	}
	return nil
}

// dropIfUnused holds sha's lock so no upload or import records the bytes
// between the holder check and the delete.
func (d *Dropper) dropIfUnused(ctx context.Context, sha string) error {
	defer d.locks.lock(sha)()
	held, err := d.held(ctx, sha)
	if err != nil {
		return err
	}
	if !held {
		if err := d.blobs.Delete(ctx, sha); err != nil {
			return err
		}
		return d.repo.ClearPendingFile(ctx, sha)
	}
	if err := d.repo.ClearPendingFile(ctx, sha); err != nil {
		return err
	}
	// The last holder may have let go, and noted the file, just before the
	// note was cleared: put it back.
	if held, err = d.held(ctx, sha); err != nil || !held {
		if addErr := d.repo.AddPendingFile(ctx, sha); addErr != nil {
			return addErr
		}
	}
	return err
}

func (d *Dropper) held(ctx context.Context, sha string) (bool, error) {
	n, err := d.repo.FileHolders(ctx, sha)
	if err != nil || n > 0 {
		return n > 0, err
	}
	return d.repo.UploadExpected(ctx, sha, d.clock.Now().Add(-UploadGrantTTL))
}
