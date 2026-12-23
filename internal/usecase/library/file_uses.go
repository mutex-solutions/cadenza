package library

// Files in use. A post, reply or draft takes hold of its files in the
// transaction that stores it, and the sweep forgets a file under the same row
// lock, so a file is never deleted while something starts to use it.

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// unusedAfter is how long the sweep leaves a file nothing uses: since it was
// stored, and since the owner last changed any draft. A draft discarded in
// one tab is saved again from another tab that still has it open, and an
// editor can put back a picture that was just removed.
const unusedAfter = 24 * time.Hour

// OwnedFile is one owner's record of a stored file.
type OwnedFile struct {
	Owner  kernel.OwnerID
	SHA256 string
}

// FileUses knows which of the owners' stored files something still uses.
type FileUses interface {
	// HoldFiles takes the row locks of the owner's records of these files
	// until the transaction ends, so a sweep can't forget them before what
	// uses them is stored. A Conflict error if a record is gone.
	HoldFiles(ctx context.Context, owner kernel.OwnerID, sha256s []string) error
	// UnpostedFiles lists files stored before before that no artifact has,
	// of owners who changed no draft since, with a hash from from on and below
	// below, by hash, at most limit. A draft or a copy may still use them.
	UnpostedFiles(ctx context.Context, before time.Time, from, below string, limit int) ([]OwnedFile, error)
	// FileUsed reports whether an artifact, draft or held copy of the owner
	// uses the file.
	FileUsed(ctx context.Context, f OwnedFile) (bool, error)
	// ForgetUnused drops the owner's record of the file and notes its bytes
	// as a pending deletion, unless something uses it by now.
	ForgetUnused(ctx context.Context, f OwnedFile) error
}

// holdFiles is HoldFiles for refs and their previews.
func holdFiles(ctx context.Context, r Repo, owner kernel.OwnerID, refs []media.FileRef) error {
	return r.HoldFiles(ctx, owner, hashes(withPreviews(refs)))
}

// createPost stores p once it holds p's files.
func createPost(ctx context.Context, r Repo, p *Post) error {
	if err := r.HoldFiles(ctx, p.Owner, p.Files); err != nil {
		return err
	}
	return r.CreatePost(ctx, p)
}

// forgetUnusedFiles lets go of files nothing uses: what a discarded or edited
// draft leaves, and files stored for something that was never saved. Each
// sweep checks sweepBatch files from another place among the hashes, so on a
// server with many that are in use every file still gets its turn.
func (s *Service) forgetUnusedFiles(ctx context.Context) error {
	now := s.clock.Now()
	start := kernel.HashSecret(now.UTC().Format(time.RFC3339Nano))
	before := now.Add(-unusedAfter)
	const pastEveryHash = "g"
	files, err := s.store.UnpostedFiles(ctx, before, start, pastEveryHash, sweepBatch)
	if err != nil {
		return err
	}
	if left := sweepBatch - len(files); left > 0 {
		rest, err := s.store.UnpostedFiles(ctx, before, "", start, left)
		if err != nil {
			return err
		}
		files = slices.Concat(files, rest)
	}
	var errs []error
	for _, f := range files {
		used, err := s.store.FileUsed(ctx, f)
		if err == nil && !used {
			err = s.store.InTx(ctx, func(r Repo) error { return r.ForgetUnused(ctx, f) })
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
