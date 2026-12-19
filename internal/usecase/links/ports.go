package links

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Artifacts finds the owner's own artifacts (library).
type Artifacts interface {
	// ArtifactTitle is the title of the owner's artifact, or a not-found
	// error when it doesn't exist.
	ArtifactTitle(ctx context.Context, owner kernel.OwnerID, id string) (string, error)
}

// Copy is a copy this server holds as a share host.
type Copy struct {
	Title string
	// PendingShare is set instead of Title when the copy was sent to the
	// viewer and waits for them to accept: the share's id.
	PendingShare string
}

// Copies finds the copies this server holds (the sharing context).
type Copies interface {
	// PublicCopy is the public copy at /p/<slug>, or not found.
	PublicCopy(ctx context.Context, slug string) (Copy, error)
	// SharedCopy is the copy at /s/<slug> if it was sent to viewer (pending
	// while they haven't accepted it), and not found otherwise (missing and
	// not shared look the same).
	SharedCopy(ctx context.Context, slug string, viewer kernel.OwnerID) (Copy, error)
}
