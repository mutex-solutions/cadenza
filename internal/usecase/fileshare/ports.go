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
	Stat(ctx context.Context, sha256 string) (size int64, exists bool, err error)
	// VerifiesHash reports whether the store refuses uploaded bytes that don't
	// have the hash they are stored under.
	VerifiesHash() bool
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
	// CheckImport refuses what Import would, before the files are stored, and
	// returns the files the artifact will show and the bytes its text takes.
	CheckImport(ctx context.Context, in *library.Imported, read library.ReadImported) (shown []media.FileRef, text int64, err error)
	Import(ctx context.Context, owner kernel.OwnerID, in library.Imported) (library.PublishOutput, error)
}

// Quota refuses new or exported files over an account's storage limit.
type Quota interface {
	AllowBytes(ctx context.Context, owner kernel.OwnerID, add int64) error
	// AllowKept is for files nothing uses, which have a limit of their own.
	AllowKept(ctx context.Context, owner kernel.OwnerID, add int64) error
}

// Files records the owner's stored files and signs links to them.
type Files interface {
	Confirm(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error
	// ConfirmKept is Confirm for a .cadenza file that is opened or looked at:
	// nothing uses it, only what is inside it.
	ConfirmKept(ctx context.Context, owner kernel.OwnerID, ref media.FileRef) error
	// Recorded says which files the owner has on record at just their size.
	Recorded(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) (map[string]bool, error)
	// LockFiles keeps files from being dropped as unused until its unlock.
	LockFiles(sha256s []string) func()
	// DropWritten deletes the bytes the server wrote of the files nobody has on
	// record or is uploading.
	DropWritten(ctx context.Context, sha256s []string) error
	// Adopt records files whose bytes the server wrote for the owner and that
	// nothing uses, within the limit of those.
	Adopt(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error
	// AdoptWith is Adopt together with the change that uses the files, which
	// takes text more bytes of the account's room: store records them in its own
	// transaction.
	AdoptWith(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef, text int64, store func(files.RecordFiles) error) error
	// AdoptedURL signs a link to a file adopted just now.
	AdoptedURL(ctx context.Context, ref media.FileRef) (files.FileURL, error)
	// Open opens the bytes of a file the owner has.
	Open(ctx context.Context, owner kernel.OwnerID, sha256 string) (io.ReadCloser, error)
}
