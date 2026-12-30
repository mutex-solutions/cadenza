package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// OpenLink is a link with what it leads to.
type OpenLink struct {
	sharingdomain.ShareLink
	Title, Kind string
	SenderName  string // when the link was made
	UpdatedAt   time.Time
	// Stopped is whether the address it was mailed to stopped all invites while
	// it waited: it lets nobody in, and the owner isn't told.
	Stopped bool
}

// ShareLinkRepo stores the links of artifacts, and lets people in by them.
// Whoever changes a link, or lets somebody in, holds the artifact.
type ShareLinkRepo interface {
	CreateShareLink(ctx context.Context, l *sharingdomain.ShareLink) error
	// GetShareLink finds a link of anybody's by its id, deleted ones too.
	GetShareLink(ctx context.Context, id string) (*sharingdomain.ShareLink, error)
	// ListShareLinks lists the links an owner made of an artifact and did not
	// delete, newest first; those in emailed invitations are in ListMailedLinks.
	ListShareLinks(ctx context.Context, owner kernel.OwnerID, artifactID string) ([]sharingdomain.ShareLink, error)
	// FindShareLink finds a link by the fingerprint of its token. One whose
	// owner is suspended, or whose artifact is deleted or taken down, is a
	// NotFound error.
	FindShareLink(ctx context.Context, tokenHash string) (*OpenLink, error)
	// UpdateShareLink stores everything of l that can change; a NotFound error
	// if it was deleted since it was read: that is final.
	UpdateShareLink(ctx context.Context, l *sharingdomain.ShareLink) error
	// UseShareLink records who accepted a link for one person; false if
	// somebody was first, or it was shut or renewed since it was read.
	UseShareLink(ctx context.Context, l *sharingdomain.ShareLink, by kernel.OwnerID, at time.Time) (bool, error)
	// AcceptShareLink lets person in by l with role; false when the owner
	// removed them, or they are in already.
	AcceptShareLink(ctx context.Context, l *sharingdomain.ShareLink, person kernel.OwnerID, role string, at time.Time) (bool, error)
}
