package account

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/requestgroup"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

func zipFileSize(f *zip.File) (int64, error) {
	if f.UncompressedSize64 > uint64(media.MaxVideoBytes) {
		return 0, kernel.Invalid("file %s in the export is too large", f.Name)
	}
	return int64(f.UncompressedSize64), nil
}

// zipHashReader checks the entry's size and SHA-256 as WriteBlob consumes
// it, so the bytes are read once, not once to check and again to store.
type zipHashReader struct {
	r       io.Reader
	h       hash.Hash
	n       int64
	size    int64
	sha     string
	checked bool
	bad     error
}

func (z *zipHashReader) Read(p []byte) (int, error) {
	if z.bad != nil {
		return 0, z.bad
	}
	n, err := z.r.Read(p)
	if n > 0 {
		_, _ = z.h.Write(p[:n])
		z.n += int64(n)
		if z.n > z.size {
			z.bad = errZipHash(z.sha)
			return n, z.bad
		}
	}
	if err != nil && !errors.Is(err, io.EOF) {
		damaged := kernel.Invalid("the export is damaged: file %s cannot be read", z.sha).
			WithFix("export it again from the server it came from")
		damaged.Err = err
		z.bad = damaged
		return n, damaged
	}
	if errors.Is(err, io.EOF) && !z.checked {
		z.checked = true
		if z.n != z.size || hex.EncodeToString(z.h.Sum(nil)) != z.sha {
			z.bad = errZipHash(z.sha)
			return n, z.bad
		}
	}
	return n, err
}

func errZipHash(sha string) error {
	return kernel.Invalid("file %s in the export does not match its hash", sha).
		WithFix("export it again from the server it came from")
}

// Keep the bytes through commit, but release them before cleaning up a failed import.
func (s *Service) storeImport(ctx context.Context, owner kernel.OwnerID, tables []Table, blobs map[string]*zip.File) ([]string, error) {
	var bytes uint64
	for _, f := range blobs {
		bytes += f.UncompressedSize64
	}
	allowed := 5*time.Minute + time.Duration(bytes)*time.Second/(1<<20) + time.Duration(len(blobs))*10*time.Millisecond
	ctx, cancel := context.WithTimeout(ctx, allowed)
	defer cancel()
	hashes := blobHashes(blobs)
	defer s.d.Sweeper.LockFiles(hashes)()
	if err := s.d.Sweeper.Settled(ctx, hashes...); err != nil {
		return nil, err
	}
	written, err := s.putFiles(ctx, blobs)
	if err != nil {
		return written, err
	}
	// No upload takes the room between the check and the commit.
	defer s.d.Sweeper.LockRoom(owner)()
	return written, s.d.Archive.ImportRows(ctx, owner, func(r Repo) error {
		// The account may have closed while the files were written.
		if err := r.CheckAccount(ctx, owner); err != nil {
			return err
		}
		return s.checkImportQuota(ctx, r, owner, tables)
	}, tables)
}

// importWrites is how many files an import stores at a time: each waits
// mostly for storage, so one after the other takes minutes for many.
const importWrites = 8

// putFiles stores each file's bytes, checked against its hash whatever the
// backend checks. It returns the hashes it newly wrote, so a failed import
// can remove them. The first failure stops the others.
func (s *Service) putFiles(ctx context.Context, blobs map[string]*zip.File) ([]string, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var mu sync.Mutex
	var written []string
	writers := requestgroup.Group{Cancel: func() { stop(context.Canceled) }}
	free := make(chan struct{}, importWrites)
	for sha, f := range blobs {
		free <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		writers.Go(func() {
			defer func() { <-free }()
			err := s.putFile(ctx, sha, f, func() {
				mu.Lock()
				defer mu.Unlock()
				written = append(written, sha)
			})
			if err != nil {
				stop(err) // only the first counts
			}
		})
	}
	writers.Wait()
	return written, context.Cause(ctx)
}

// putFile stores one file; it calls isNew for one storage lacked, unless its bytes
// were refused: those are never stored.
func (s *Service) putFile(ctx context.Context, sha string, f *zip.File, isNew func()) error {
	size, err := zipFileSize(f)
	if err != nil {
		return err
	}
	_, exists, err := s.d.Blobs.Stat(ctx, sha)
	if err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return kernel.Invalid("the export is damaged: %s", f.Name)
	}
	defer rc.Close()
	reader := &zipHashReader{r: rc, h: sha256.New(), size: size, sha: sha}
	if exists {
		// Keep a good upload's proof, but still validate the archive and
		// replace damaged stored bytes as before.
		same, checkErr := files.StoredBytes(ctx, s.d.Blobs.ReadBlob, sha, size)
		if checkErr != nil {
			return checkErr
		}
		if same {
			_, err = io.Copy(io.Discard, reader)
		} else {
			err = s.d.Blobs.WriteBlob(ctx, sha, size, reader)
		}
	} else {
		src := &files.MissingBlob{Reader: reader}
		err = s.d.Blobs.WriteBlob(ctx, sha, size, src)
		if !src.Reused && reader.bad == nil && !kernel.Is(err, kernel.KindInvalid) {
			isNew()
		}
	}
	if reader.bad != nil {
		return reader.bad
	}
	if err != nil {
		return err
	}
	if !reader.checked || reader.n != size {
		return errZipHash(sha)
	}
	return nil
}

// dropBlobs removes the bytes an import wrote when its rows did not go in,
// but only those no owner holds any more: blobs are content-addressed and
// shared across accounts, so another account may keep the same file.
func (s *Service) dropBlobs(ctx context.Context, shas []string) error {
	if len(shas) == 0 {
		return nil
	}
	return s.d.Sweeper.DropWritten(context.WithoutCancel(ctx), shas)
}
