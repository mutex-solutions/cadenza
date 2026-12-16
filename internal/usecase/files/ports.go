package files

import (
	"context"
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

// Quota refuses new files over an account's storage limit (package account).
type Quota interface {
	AllowBytes(ctx context.Context, owner kernel.OwnerID, add int64) error
}
