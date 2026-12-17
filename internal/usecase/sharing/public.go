package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// PublicCopy is the copy at /p/<slug>: public and not removed.
func (s *Service) PublicCopy(ctx context.Context, slug string) (*Copy, error) {
	c, err := s.bySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if c.Audience != sharingdomain.AudiencePublic {
		return nil, kernel.NotFound("no such page")
	}
	return c, nil
}

// PersonCopy is the copy at /s/<slug> for a signed-in viewer: its
// recipient, once accepted, or its sender (R38: the server checks who opens it).
func (s *Service) PersonCopy(ctx context.Context, viewer kernel.OwnerID, slug string) (*Copy, error) {
	c, err := s.bySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if c.Audience != sharingdomain.AudiencePerson {
		return nil, kernel.NotFound("no such page")
	}
	if c.Owner == viewer {
		return c, nil
	}
	_, err = s.SharedCopy(ctx, viewer, c.ID)
	if kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindForbidden) {
		return nil, kernel.NotFound("no such page")
	}
	return c, err
}

// CopyFile signs a link to one of a copy's files, for its page.
func (s *Service) CopyFile(ctx context.Context, c *Copy, sha256 string) (files.FileURL, error) {
	return s.copyFile(ctx, c, sha256)
}

func (s *Service) bySlug(ctx context.Context, slug string) (*Copy, error) {
	if slug == "" || len(slug) > kernel.MaxIDBytes {
		return nil, kernel.NotFound("no such page")
	}
	c, err := s.d.Store.GetCopyBySlug(ctx, slug)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && (c.Removed() || s.suspended(c.Owner)) {
		return nil, kernel.NotFound("no such page")
	}
	return c, err
}
