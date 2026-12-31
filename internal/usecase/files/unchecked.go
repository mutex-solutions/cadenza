package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// A store without checksum checks gets every upload at a per-grant key.
func (s *Service) presignPut(ctx context.Context, uploadID string, ref media.FileRef, ttl time.Duration) (Upload, error) {
	if s.blobs.VerifiesHash() {
		return s.blobs.PresignPut(ctx, uploadID, ref, ttl)
	}
	u, ok := s.blobs.(UncheckedStore)
	if !ok {
		return Upload{}, errors.New("a store that can't check uploads must implement UncheckedStore")
	}
	return u.PresignStagedPut(ctx, uploadID, ref, ttl)
}

// Also accept direct uploads signed before the switch to staging, after
// checking their bytes against the grant.
func (s *Service) uploadMatchesGrant(ctx context.Context, ref media.FileRef, grants []Grant, sessionID string) (Grant, bool, error) {
	grant, matched, err := s.blobMatchesGrant(ctx, ref, grants)
	if err != nil || s.blobs.VerifiesHash() {
		return grant, matched, err
	}
	u, ok := s.blobs.(UncheckedStore)
	if !ok {
		return Grant{}, false, nil
	}
	if !matched {
		own := ownGrants(grants, sessionID)
		for _, g := range own[:min(len(own), maxSpareKeys)] {
			if ok, err := s.stagedMatchesGrant(ctx, u, ref, g); err != nil || ok {
				g.spare = ok
				return g, ok, err
			}
		}
		return Grant{}, false, nil
	}
	same, err := StoredBytes(ctx, s.blobs.ReadBlob, ref.SHA256, grant.Size)
	if err != nil || same {
		return grant, same, err
	}
	// This grant wrote other bytes under the hash: drop them unless someone
	// holds the file (a race the store can't prevent), so the hash is free
	// for its real bytes.
	if err := s.dropper.dropUnheld(ctx, ref.SHA256, false); err != nil {
		return Grant{}, false, kernel.Unavailable("file storage is not reachable")
	}
	return Grant{}, false, nil
}

// maxSpareKeys is how many of a session's latest uploads of one file are
// looked for at their spare keys.
const maxSpareKeys = 4

// Publish the exact stream checked by WriteBlob, not a second read of the key.
func (s *Service) stagedMatchesGrant(ctx context.Context, u UncheckedStore, ref media.FileRef, grant Grant) (bool, error) {
	if grant.Size <= 0 || !sizeMatches(ref.Size, grant.Size) {
		return false, nil
	}
	rc, err := u.ReadStaged(ctx, grant.UploadID)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, kernel.Unavailable("file storage is not reachable")
	}
	defer rc.Close()
	if err := s.dropper.Settled(ctx, ref.SHA256); err != nil {
		return false, err
	}
	src := &readBack{r: rc}
	err = u.WriteBlob(ctx, ref.SHA256, grant.Size, src)
	if !kernel.Is(err, kernel.KindInvalid) {
		return err == nil, err
	}
	if src.failed.Load() {
		return false, kernel.Unavailable("file storage is not reachable")
	}
	return false, s.dropSpare(ctx, Grant{UploadID: grant.UploadID, spare: true})
}

// readBack notes that reading an upload back failed. Bytes that could not be
// read are not wrong bytes: the upload stays for the next try.
type readBack struct {
	r      io.Reader
	failed atomic.Bool
}

func (b *readBack) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		b.failed.Store(true)
	}
	return n, err
}

// dropSpare removes the spare key a grant's upload is at, if it is at one: the
// stored copy already has those bytes.
func (s *Service) dropSpare(ctx context.Context, grant Grant) error {
	u, ok := s.blobs.(UncheckedStore)
	if !grant.spare || !ok {
		return nil
	}
	if err := u.DeleteStaged(ctx, grant.UploadID); err != nil {
		return kernel.Unavailable("file storage is not reachable")
	}
	return nil
}

// StoredBytes reports whether the bytes read returns are exactly size long and
// have the SHA-256 sha. Bytes that aren't there are a plain no.
func StoredBytes(ctx context.Context, read func(context.Context, string) (io.ReadCloser, error), sha string, size int64) (bool, error) {
	rc, err := read(ctx, sha)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, kernel.Unavailable("file storage is not reachable")
	}
	defer rc.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(rc, size+1))
	if err != nil {
		return false, kernel.Unavailable("file storage is not reachable")
	}
	return n == size && hex.EncodeToString(h.Sum(nil)) == sha, nil
}
