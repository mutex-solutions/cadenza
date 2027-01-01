package files

import (
	"context"
	"io"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// BlobStore is object storage addressed by media.ObjectKey(sha256).
type BlobStore interface {
	// PresignPut returns a signed upload for ref under uploadID. The store must
	// reject bytes whose SHA-256 does not match ref.SHA256 where it can (S3
	// checksum header) and record uploadID as the object's proof when the PUT
	// succeeds.
	PresignPut(ctx context.Context, uploadID string, ref media.FileRef, ttl time.Duration) (Upload, error)
	// PresignGet returns a signed download link that serves the file with this
	// content type and, for downloads, this file name.
	PresignGet(ctx context.Context, sha256, contentType, name string, ttl time.Duration) (FileURL, error)
	// VerifiesHash reports whether the store itself refuses uploaded bytes
	// whose SHA-256 is not the one signed (so an upload can never replace a
	// stored file with other bytes).
	VerifiesHash() bool
	Stat(ctx context.Context, sha256 string) (size int64, exists bool, err error)
	// UploadProof reports the object's size and the id of the upload that
	// wrote it ("" when the server wrote the bytes itself or the store cannot
	// tell). exists is false when no object is stored.
	UploadProof(ctx context.Context, sha256 string) (size int64, uploadID string, exists bool, err error)
	// ReadBlob opens the object's bytes; a NotFound error when there are none.
	ReadBlob(ctx context.Context, sha256 string) (io.ReadCloser, error)
	// Delete removes the object; deleting one that is not there succeeds.
	Delete(ctx context.Context, sha256 string) error
}

// MissingBlob asks WriteBlob to keep a matching upload that arrives
// after the caller checked storage. The store still checks the input and
// sets Reused if it kept the existing object instead of writing one.
type MissingBlob struct {
	io.Reader
	Reused bool
}

// LateDeleter is a BlobStore that may carry out a delete after it failed. The
// deletes of any other are over when Delete returns.
type LateDeleter interface {
	// DeleteMayLand is how long after a delete failed with err it may still be
	// carried out; nil stands for an unknown outcome.
	DeleteMayLand(err error) time.Duration
}

// UncheckedStore is what a BlobStore whose VerifiesHash is false (S3 with
// CADENZA_S3_CHECKSUM=none) also does, so the server checks uploads itself:
// it reads each upload back once and keeps it only if its bytes have the
// file's hash. Every upload goes to its own spare key.
type UncheckedStore interface {
	// WriteBlob checks size and hash before publishing any bytes. A mismatch is Invalid.
	WriteBlob(ctx context.Context, sha256 string, size int64, r io.Reader) error
	// PresignStagedPut is PresignPut to a spare key named by uploadID, never
	// the file's own key.
	PresignStagedPut(ctx context.Context, uploadID string, ref media.FileRef, ttl time.Duration) (Upload, error)
	// ReadStaged opens the bytes put under uploadID's spare key; a NotFound
	// error when there are none.
	ReadStaged(ctx context.Context, uploadID string) (io.ReadCloser, error)
	// DeleteStaged removes uploadID's spare key; one that is not there
	// succeeds.
	DeleteStaged(ctx context.Context, uploadID string) error
}

// ProofKeeper is a BlobStore that knows every upload that brought a file's
// bytes, not only the latest, for as long as one can be confirmed.
type ProofKeeper interface {
	HasUpload(ctx context.Context, sha256, uploadID string) (bool, error)
}

// Quota refuses new files over an account's storage limit (package account).
type Quota interface {
	AllowBytes(ctx context.Context, owner kernel.OwnerID, add int64) error
	// AllowAfter is AllowBytes for a file of a change whose earlier files, before
	// bytes, are on record and not used yet.
	AllowAfter(ctx context.Context, owner kernel.OwnerID, before, add int64) error
	// OneChange is a context for the checks of one change's files, one after the
	// other, which then read what the account uses only once.
	OneChange(ctx context.Context) context.Context
	// AllowKept refuses files that nothing uses when they are stored: they take
	// no room of those in use and have a limit of their own.
	AllowKept(ctx context.Context, owner kernel.OwnerID, add int64) error
	// StorageLimit is the most bytes the account may store; 0 for no limit.
	StorageLimit(owner kernel.OwnerID) int64
}
