package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Uploads to a store that can't check hashes itself (UncheckedStore): the
// server checks them.

// presignPut signs ref's upload. A store that takes any bytes under a hash
// gets bytes it already holds at a spare key instead, so the upload can't
// replace someone's file; the answer looks the same either way, so it says
// nothing about what another account stored.
func (s *Service) presignPut(ctx context.Context, uploadID string, ref media.FileRef) (Upload, error) {
	if s.blobs.VerifiesHash() {
		return s.blobs.PresignPut(ctx, uploadID, ref, UploadTTL)
	}
	u, ok := s.blobs.(UncheckedStore)
	if !ok {
		return Upload{}, errors.New("a store that can't check uploads must implement UncheckedStore")
	}
	_, exists, err := s.blobs.Stat(ctx, ref.SHA256)
	if err != nil {
		return Upload{}, err
	}
	if exists {
		return u.PresignStagedPut(ctx, uploadID, ref, UploadTTL)
	}
	return s.blobs.PresignPut(ctx, uploadID, ref, UploadTTL)
}

// uploadMatchesGrant is blobMatchesGrant, checked by the server itself on a
// store that takes any bytes under a hash: bytes the grant put under the
// file's key are kept only if they have its hash, and bytes it put at the
// spare key (the file was already stored) count if they have the hash too.
// Either way the bytes are read once, so the answer and its timing are the
// same whether or not another account had the file.
func (s *Service) uploadMatchesGrant(ctx context.Context, ref media.FileRef, grant Grant) (int64, bool, error) {
	size, matched, err := s.blobMatchesGrant(ctx, ref, grant)
	if err != nil || s.blobs.VerifiesHash() {
		return size, matched, err
	}
	u, ok := s.blobs.(UncheckedStore)
	if !ok {
		return 0, false, nil
	}
	if !matched {
		return s.stagedMatchesGrant(ctx, u, ref, grant)
	}
	same, err := hasHash(func() (io.ReadCloser, error) { return u.ReadBlob(ctx, ref.SHA256) }, ref.SHA256, size)
	if err != nil || same {
		return size, same, err
	}
	// This grant wrote other bytes under the hash: drop them unless someone
	// holds the file (a race the store can't prevent), so the hash is free
	// for its real bytes.
	if n, err := s.repo.FileHolders(ctx, ref.SHA256); err != nil || n > 0 {
		return 0, false, err
	}
	if err := s.blobs.Delete(ctx, ref.SHA256); err != nil {
		return 0, false, kernel.Unavailable("file storage is not reachable")
	}
	return 0, false, nil
}

// stagedMatchesGrant reports whether the grant's spare key holds the file's
// bytes at the size granted while the file is still stored, and removes the
// spare key: the stored copy already has those bytes.
func (s *Service) stagedMatchesGrant(ctx context.Context, u UncheckedStore, ref media.FileRef, grant Grant) (int64, bool, error) {
	if grant.Size <= 0 || !sizeMatches(ref.Size, grant.Size) {
		return 0, false, nil
	}
	same, err := hasHash(func() (io.ReadCloser, error) { return u.ReadStaged(ctx, grant.UploadID) }, ref.SHA256, grant.Size)
	if err != nil {
		return 0, false, err
	}
	if err := u.DeleteStaged(ctx, grant.UploadID); err != nil {
		return 0, false, kernel.Unavailable("file storage is not reachable")
	}
	if !same {
		return 0, false, nil
	}
	size, exists, err := s.blobs.Stat(ctx, ref.SHA256)
	if err != nil {
		return 0, false, kernel.Unavailable("file storage is not reachable")
	}
	return size, exists && size == grant.Size, nil
}

// hasHash reports whether the bytes open returns are exactly size long and
// have the SHA-256 sha. Bytes that aren't there are a plain no.
func hasHash(open func() (io.ReadCloser, error), sha string, size int64) (bool, error) {
	rc, err := open()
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
