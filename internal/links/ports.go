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

// Copy is a copy published on this server as a share host (step 4b).
type Copy struct {
	Title string
}

// Copies finds the copies this server hosts (step 4b, the sharing context).
type Copies interface {
	// PublicCopy is the public copy at /p/<slug>, or not found.
	PublicCopy(ctx context.Context, slug string) (Copy, error)
	// SharedCopy is the copy at /s/<slug> if it was sent to viewer, and not
	// found otherwise (missing and not shared look the same).
	SharedCopy(ctx context.Context, slug string, viewer kernel.OwnerID) (Copy, error)
}

// NoCopies is the stand-in until the server hosts copies: every copy is
// missing.
type NoCopies struct{}

// PublicCopy always reports not found.
func (NoCopies) PublicCopy(context.Context, string) (Copy, error) {
	return Copy{}, kernel.NotFound("no such public copy")
}

// SharedCopy always reports not found.
func (NoCopies) SharedCopy(context.Context, string, kernel.OwnerID) (Copy, error) {
	return Copy{}, kernel.NotFound("no such copy")
}
