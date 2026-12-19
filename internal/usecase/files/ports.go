package files

import (
	"context"
	"io"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// BlobStore is object storage addressed by media.ObjectKey(sha256).
// Implementations: infrastructure/blob/s3 (real use) and infrastructure/blob/diskblob (trial mode).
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
	// Stat reports whether the object exists and its size.
	Stat(ctx context.Context, sha256 string) (size int64, exists bool, err error)
	// UploadProof reports the object's size and the id of the upload that
	// wrote it ("" when the server wrote the bytes itself or the store cannot
	// tell). exists is false when no object is stored.
	UploadProof(ctx context.Context, sha256 string) (size int64, uploadID string, exists bool, err error)
	// Delete removes the object; deleting one that is not there succeeds.
	Delete(ctx context.Context, sha256 string) error
}

// UncheckedStore is what a BlobStore whose VerifiesHash is false (S3 with
// CADENZA_S3_CHECKSUM=none) also does, so the server checks uploads itself:
// it reads each upload back once and keeps it only if its bytes have the
// file's hash. An upload of bytes already stored goes to a spare key, so it
// can't replace them, and the answer looks the same as for a new file.
type UncheckedStore interface {
	// PresignStagedPut is PresignPut to a spare key named by uploadID, never
	// the file's own key.
	PresignStagedPut(ctx context.Context, uploadID string, ref media.FileRef, ttl time.Duration) (Upload, error)
	// ReadBlob opens the bytes stored under sha256.
	ReadBlob(ctx context.Context, sha256 string) (io.ReadCloser, error)
	// ReadStaged opens the bytes put under uploadID's spare key; a NotFound
	// error when there are none.
	ReadStaged(ctx context.Context, uploadID string) (io.ReadCloser, error)
	// DeleteStaged removes uploadID's spare key; one that is not there
	// succeeds.
	DeleteStaged(ctx context.Context, uploadID string) error
}

// Quota refuses new files over an account's storage limit (package account).
type Quota interface {
	AllowBytes(ctx context.Context, owner kernel.OwnerID, add int64) error
}
