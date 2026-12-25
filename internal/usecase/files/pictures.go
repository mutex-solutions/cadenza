package files

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// PictureSettings stores how each owner's new pictures are kept.
type PictureSettings interface {
	// KeepSharp is whether the owner keeps PNG pictures without loss; false
	// when never set.
	KeepSharp(ctx context.Context, owner kernel.OwnerID) (bool, error)
	SetKeepSharp(ctx context.Context, owner kernel.OwnerID, sharp bool, at time.Time) error
}

// KeepSharp is whether the owner's new PNG pictures are kept without loss.
// The apps and the CLI prepare pictures before they upload, so they ask first.
func (s *Service) KeepSharp(ctx context.Context, owner kernel.OwnerID) (bool, error) {
	return s.repo.KeepSharp(ctx, owner)
}

// SetKeepSharp sets how the owner's new pictures are kept; stored ones stay
// as they are.
func (s *Service) SetKeepSharp(ctx context.Context, owner kernel.OwnerID, sharp bool) error {
	return s.repo.SetKeepSharp(ctx, owner, sharp, s.clock.Now())
}
