// Package fileshare exports artifacts as signed .cadenza files and opens
// them (ADR-0021, R77–R78). The format is package cadenzafile; this is the
// server side: the signing key, who was accepted as a sender, and where an
// opened artifact came from.
package fileshare

import (
	"context"
	"io"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Blobs reads and writes stored file bytes. Packing and opening a file are
// the only times the server handles them.
type Blobs interface {
	ReadBlob(ctx context.Context, sha256 string) (io.ReadCloser, error)
	// WriteBlob stores the bytes only if they are size long and hash to sha256.
	WriteBlob(ctx context.Context, sha256 string, size int64, r io.Reader) error
	Stat(ctx context.Context, sha256 string) (size int64, exists bool, err error)
}

// Settings is the server's key-value settings, which hold the sender name,
// the accepted senders and the origins of opened artifacts.
type Settings interface {
	GetSetting(ctx context.Context, key string) (string, error) // NotFound if unset
	SetSetting(ctx context.Context, key, value string) error
}

// Library reads an artifact to export and adds an opened one.
type Library interface {
	Export(ctx context.Context, owner kernel.OwnerID, id string) (library.Exported, error)
	Import(ctx context.Context, owner kernel.OwnerID, in library.Imported) (spec.PublishOutput, error)
}

// Files records the owner's stored files and signs links to them.
type Files interface {
	Confirm(ctx context.Context, owner kernel.OwnerID, refs []media.FileRef) error
	DownloadURL(ctx context.Context, owner kernel.OwnerID, sha256 string) (spec.FileURL, error)
}
