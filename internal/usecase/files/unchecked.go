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
// file's key are kept only if they have its hash, and bytes the session put at
// a spare key (the file was already stored) count if they have the hash too.
// Either way the bytes are read once, so the answer and its timing are the
// same whether or not another account had the file.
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
	same, err := hasHash(func() (io.ReadCloser, error) { return s.blobs.ReadBlob(ctx, ref.SHA256) }, ref.SHA256, grant.Size)
	if err != nil || same {
		return grant, same, err
	}
	// This grant wrote other bytes under the hash: drop them unless someone
	// holds the file (a race the store can't prevent), so the hash is free
	// for its real bytes.
	if n, err := s.repo.FileHolders(ctx, ref.SHA256); err != nil || n > 0 {
		return Grant{}, false, err
	}
	if err := s.dropper.delete(ctx, ref.SHA256); err != nil {
		return Grant{}, false, kernel.Unavailable("file storage is not reachable")
	}
	return Grant{}, false, nil
}

// maxSpareKeys is how many of a session's latest uploads of one file are
// looked for at their spare keys.
const maxSpareKeys = 4

// stagedMatchesGrant reports whether the grant's spare key holds the file's
// bytes at the size granted while the file is still stored. A key with other
// bytes is removed; one with the right ones is the proof of the upload, which
// dropSpare removes once it is used.
func (s *Service) stagedMatchesGrant(ctx context.Context, u UncheckedStore, ref media.FileRef, grant Grant) (bool, error) {
	if grant.Size <= 0 || !sizeMatches(ref.Size, grant.Size) {
		return false, nil
	}
	same, err := hasHash(func() (io.ReadCloser, error) { return u.ReadStaged(ctx, grant.UploadID) }, ref.SHA256, grant.Size)
	if err != nil {
		return false, err
	}
	if !same {
		return false, s.dropSpare(ctx, Grant{UploadID: grant.UploadID, spare: true})
	}
	size, exists, err := s.blobs.Stat(ctx, ref.SHA256)
	if err != nil {
		return false, kernel.Unavailable("file storage is not reachable")
	}
	if !exists || size != grant.Size {
		return false, s.dropSpare(ctx, Grant{UploadID: grant.UploadID, spare: true})
	}
	return true, s.dropper.Settled(ctx, ref.SHA256)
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
