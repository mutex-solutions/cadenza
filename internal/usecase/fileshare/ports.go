package fileshare

import (
	"context"
	"io"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Blobs reads and writes stored file bytes. Packing and opening a file are
// the only times the server handles them.
type Blobs interface {
	ReadBlob(ctx context.Context, sha256 string) (io.ReadCloser, error)
	// WriteBlob stores the bytes only if they are size long and hash to sha256.
	WriteBlob(ctx context.Context, sha256 string, size int64, r io.Reader) error
}

// Settings is the server's key-value settings, which hold the sender name,
// the accepted senders, the origins of opened artifacts and what was opened
// from each original.
type Settings interface {
	GetSetting(ctx context.Context, key string) (string, error) // NotFound if unset
	SetSetting(ctx context.Context, key, value string) error
}

// Library reads an artifact to export and adds an opened one.
type Library interface {
	Export(ctx context.Context, owner kernel.OwnerID, id string, version int) (library.Exported, error)
	// RoomForArtifact refuses a new artifact over the account's limit.
	RoomForArtifact(ctx context.Context, owner kernel.OwnerID) error
	Import(ctx context.Context, owner kernel.OwnerID, in library.Imported) (library.PublishOutput, error)
}

// Quota refuses new or exported files over an account's storage limit.
type Quota interface {
	AllowBytes(ctx context.Context, owner kernel.OwnerID, add int64) error
}

// Files records the owner's stored files and signs links to them.
type Files interface {
	Confirm(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error
	// Adopt records files whose bytes the server wrote for the owner.
	Adopt(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error
	DownloadURL(ctx context.Context, owner kernel.OwnerID, sha256, name string) (files.FileURL, error)
	// Open opens the bytes of a file the owner has.
	Open(ctx context.Context, owner kernel.OwnerID, sha256 string) (io.ReadCloser, error)
}
