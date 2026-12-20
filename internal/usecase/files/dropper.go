package files

import "context"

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

// DropUnused deletes the bytes of each file no owner keeps a record of any
// more.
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
	n, err := d.repo.FileHolders(ctx, sha)
	if err != nil || n > 0 {
		return err
	}
	return d.blobs.Delete(ctx, sha)
}
