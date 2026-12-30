package sharing

import (
	"context"
	"crypto/subtle"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// PublicCopy is the copy at /p/<slug>: public, not removed and open. One that
// is switched off or ended is "not found" with ReasonOff.
func (s *Service) PublicCopy(ctx context.Context, slug string) (*Copy, error) {
	c, err := s.heldPublic(ctx, slug)
	if err == nil && c.Page.Shut(s.d.Clock.Now()) {
		return nil, errOff()
	}
	return c, err
}

func errOff() error {
	return kernel.NotFound("this link was switched off").WithReason(kernel.ReasonOff)
}

// heldPublic is the copy at /p/<slug>, also while it is switched off or ended.
func (s *Service) heldPublic(ctx context.Context, slug string) (*Copy, error) {
	return s.bySlug(ctx, slug, sharingdomain.AudiencePublic)
}

// RemovablePublic is the copy at /p/<slug> if viewer may take it down, also
// while it is switched off or ended; for anyone else there is no page.
func (s *Service) RemovablePublic(ctx context.Context, viewer kernel.OwnerID, slug string) (*Copy, error) {
	c, err := s.heldPublic(ctx, slug)
	if err != nil {
		return nil, err
	}
	ok, err := s.MayRemovePublic(ctx, viewer, c)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, kernel.NotFound("no such page")
	}
	return c, nil
}

// HiddenPublic reports whether the public copy at slug is only hidden: not
// removed, but its account is suspended, so it comes back when that ends.
// Only who names the copy's id is told: its sender, never a visitor.
func (s *Service) HiddenPublic(ctx context.Context, slug, id string) bool {
	if id == "" || !s.publicMode() {
		return false
	}
	c, err := s.copyBySlug(ctx, slug)
	return err == nil && c.Audience == sharingdomain.AudiencePublic && !c.Removed() && s.suspended(c.Owner) &&
		subtle.ConstantTimeCompare([]byte(c.ID), []byte(id)) == 1
}

// MayRemovePublic reports whether viewer may take a public page down: the
// account it was published to, or an admin of this server.
func (s *Service) MayRemovePublic(ctx context.Context, viewer kernel.OwnerID, c *Copy) (bool, error) {
	if viewer == "" || c.Audience != sharingdomain.AudiencePublic {
		return false, nil
	}
	if c.Owner == viewer {
		return true, nil
	}
	a, err := s.d.Accounts.Get(ctx, viewer)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return a.Admin() && !a.Suspended(), nil
}

// RemovePublic takes the page at /p/<slug> down for the account it was
// published to or an admin: the link stops working, whatever became of the
// source that sent it. Anyone else finds no page to remove.
func (s *Service) RemovePublic(ctx context.Context, viewer kernel.OwnerID, slug string) error {
	c, err := s.RemovablePublic(ctx, viewer, slug)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, c.Owner); err != nil {
			return err
		}
		now, err := r.GetCopy(ctx, c.ID)
		if err != nil {
			return err
		}
		if now.Removed() {
			return kernel.NotFound("no such page")
		}
		at := s.d.Clock.Now()
		if err := s.takeBack(ctx, r, rec, now, at); err != nil {
			return err
		}
		return s.removePageSent(ctx, r, rec, now, viewer, at)
	})
}

// CheckPersonLink checks the link before asking someone to sign in, without returning the copy.
func (s *Service) CheckPersonLink(ctx context.Context, slug string) error {
	_, err := s.bySlug(ctx, slug, sharingdomain.AudiencePerson)
	return err
}

// CheckReportTarget accepts only a live copy or one of that copy's files, and
// returns what a report about it keeps. Anyone with the address can report,
// and every admin reads these reports, so a copy sent to a person gives only
// its version: its recipient reports it with its text (ReportShared).
func (s *Service) CheckReportTarget(ctx context.Context, path string) (legal.Shown, error) {
	if id, ok := strings.CutPrefix(path, shareLinkPath); ok {
		return s.reportedLink(ctx, id)
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) != 2 && len(parts) != 4 {
		return legal.Shown{}, kernel.NotFound("no such page")
	}
	var audience string
	switch parts[0] {
	case "p":
		audience = sharingdomain.AudiencePublic
	case "s":
		audience = sharingdomain.AudiencePerson
	default:
		return legal.Shown{}, kernel.NotFound("no such page")
	}
	var c *Copy
	var err error
	if audience == sharingdomain.AudiencePublic {
		c, err = s.bySlug(ctx, parts[1], audience)
	} else {
		c, err = s.sentHere(ctx, parts[1])
	}
	if err != nil {
		return legal.Shown{}, err
	}
	if audience == sharingdomain.AudiencePublic && c.Page.Shut(s.d.Clock.Now()) {
		return legal.Shown{}, kernel.NotFound("no such page")
	}
	if len(parts) == 4 && (parts[2] != "files" || !c.HasFile(parts[3])) {
		return legal.Shown{}, kernel.NotFound("no such page")
	}
	shown := legal.Shown{Owner: c.Owner, Version: c.Content.Version, At: c.UpdatedAt}
	if c.Audience == sharingdomain.AudienceLink {
		// A takedown is of the copy, and a new link must not get around it.
		shown.Path = c.path() + strings.TrimPrefix(path, "/s/"+parts[1])
	}
	if audience == sharingdomain.AudiencePublic {
		shown.Title, shown.Summary = c.Content.Title, c.Content.Summary
	}
	return shown, nil
}

// sentHere is the copy at /s/<slug>: one sent to a person, one by link that
// its readers opened, or the one a link leads to.
func (s *Service) sentHere(ctx context.Context, slug string) (*Copy, error) {
	for _, audience := range []string{sharingdomain.AudiencePerson, sharingdomain.AudienceLink} {
		if c, err := s.bySlug(ctx, slug, audience); !kernel.Is(err, kernel.KindNotFound) {
			return c, err
		}
	}
	return s.byDoor(ctx, s.d.Store, slug)
}

// PersonCopy is the copy at /s/<slug> for a signed-in viewer: its
// recipient, once accepted, or its sender: the server checks who opens it.
func (s *Service) PersonCopy(ctx context.Context, viewer kernel.OwnerID, slug string) (*Copy, error) {
	c, err := s.sentHere(ctx, slug)
	if err != nil {
		return nil, err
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

// Sender is who sent a copy, as viewer may know them (profileFor).
func (s *Service) Sender(ctx context.Context, viewer kernel.OwnerID, c *Copy) (Person, error) {
	p, err := s.profileFor(ctx, viewer, c.Owner)
	return personView(p, s.server(), nil), err
}

// PersonRequest is the share request at /s/<slug> while it waits for
// viewer to answer: who sent it and what kind of thing it is, never its
// title or content. Anything else is "not found".
func (s *Service) PersonRequest(ctx context.Context, viewer kernel.OwnerID, slug string) (SharedItem, error) {
	c, err := s.bySlug(ctx, slug, sharingdomain.AudiencePerson)
	if err != nil {
		return SharedItem{}, err
	}
	if c.Owner == viewer {
		return SharedItem{}, kernel.NotFound("no such page")
	}
	row, err := s.visible(ctx, s.d.Store, viewer, c.ID)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && row.Recipient.State != sharingdomain.ShareRequest {
		return SharedItem{}, kernel.NotFound("no such page")
	}
	if err != nil {
		return SharedItem{}, err
	}
	return s.ownItem(ctx, row)
}

// CopyFile signs a link to one of a copy's files, for its page.
func (s *Service) CopyFile(ctx context.Context, c *Copy, sha256 string) (files.FileURL, error) {
	return s.copyFile(ctx, c, sha256)
}

func (s *Service) bySlug(ctx context.Context, slug, audience string) (*Copy, error) {
	if audience == sharingdomain.AudiencePublic && !s.publicMode() {
		return nil, kernel.NotFound("no such page")
	}
	c, err := s.copyBySlug(ctx, slug)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && (c.Audience != audience || c.Removed() || s.suspended(c.Owner)) {
		return nil, kernel.NotFound("no such page")
	}
	return c, err
}

func (s *Service) copyBySlug(ctx context.Context, slug string) (*Copy, error) {
	if slug == "" || kernel.CheckText("slug", slug, kernel.MaxIDBytes) != nil {
		return nil, noSuchPage()
	}
	return s.d.Store.GetCopyBySlug(ctx, slug)
}
