package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Shared is Shared with you and the share requests, from one person or
// everyone (R39, R60, R64). A request shows who sent it and what kind of
// thing it is, never its title or content.
func (s *Service) Shared(ctx context.Context, owner kernel.OwnerID, from string) (SharedList, error) {
	rows, err := s.d.Store.ListShared(ctx, owner, kernel.OwnerID(from))
	if err != nil {
		return SharedList{}, err
	}
	contacts, err := s.d.Store.ListContacts(ctx, owner)
	if err != nil {
		return SharedList{}, err
	}
	out := SharedList{Items: make([]SharedItem, 0, len(rows))}
	for i := range rows {
		if !rows[i].Recipient.Visible() || s.suspended(rows[i].Copy.Owner) {
			continue
		}
		item, err := s.item(ctx, &rows[i], contacts)
		if err != nil {
			return SharedList{}, err
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// item is one shared copy as its recipient sees it.
func (s *Service) item(ctx context.Context, row *Shared, contacts []sharingdomain.Profile) (SharedItem, error) {
	from, err := s.person(ctx, row.Copy.Owner, contacts)
	if err != nil {
		return SharedItem{}, err
	}
	c, rc := &row.Copy, &row.Recipient
	it := SharedItem{ID: c.ID, From: from, State: rc.State, Kind: c.Content.Kind, SentBy: c.SentBy,
		CreatedAt: kernel.Millis(rc.CreatedAt), UpdatedAt: kernel.Millis(c.UpdatedAt)}
	if rc.State == sharingdomain.ShareAccepted {
		it.Title, it.Version, it.Link = c.Content.Title, c.Content.Version, s.link(ctx, c)
	}
	return it, nil
}

// person is an account as others see it, flagged when it looks like one of
// the viewer's contacts (R74).
func (s *Service) person(ctx context.Context, id kernel.OwnerID, contacts []sharingdomain.Profile) (Person, error) {
	p, err := s.d.Store.GetProfile(ctx, id)
	if err != nil {
		return Person{}, err
	}
	return personView(p, s.server(), contacts), nil
}

// SharedCopy is an accepted copy with its content; opening it is recorded,
// which a contact's sender sees as "Opened" (R72).
func (s *Service) SharedCopy(ctx context.Context, owner kernel.OwnerID, id string) (SharedCopy, error) {
	row, err := s.accepted(ctx, owner, id)
	if err != nil {
		return SharedCopy{}, err
	}
	if row.Recipient.OpenedAt.IsZero() {
		row.Recipient.Open(s.d.Clock.Now())
		if err := s.d.Store.UpdateRecipient(ctx, &row.Recipient); err != nil {
			return SharedCopy{}, err
		}
	}
	contacts, err := s.d.Store.ListContacts(ctx, owner)
	if err != nil {
		return SharedCopy{}, err
	}
	item, err := s.item(ctx, row, contacts)
	if err != nil {
		return SharedCopy{}, err
	}
	return SharedCopy{Item: item, Content: viewable(&row.Copy), Origin: row.Copy.Origin}, nil
}

// SharedFile signs a link to a file of an accepted copy.
func (s *Service) SharedFile(ctx context.Context, owner kernel.OwnerID, id, sha256 string) (files.FileURL, error) {
	row, err := s.accepted(ctx, owner, id)
	if err != nil {
		return files.FileURL{}, err
	}
	return s.copyFile(ctx, &row.Copy, sha256)
}

// copyFile signs a link to one of the copy's files, and only those: an
// attached file, or one its filled templates refer to.
func (s *Service) copyFile(ctx context.Context, c *Copy, sha256 string) (files.FileURL, error) {
	if !media.ValidSHA256(sha256) || !c.HasFile(sha256) {
		return files.FileURL{}, kernel.NotFound("file not found")
	}
	return s.d.Files.DownloadURL(ctx, c.Owner, sha256)
}

// SharedTitle shows a request's title, only when asked (Show title, R60).
func (s *Service) SharedTitle(ctx context.Context, owner kernel.OwnerID, id string) (ShareTitle, error) {
	row, err := s.visible(ctx, s.d.Store, owner, id)
	if err != nil {
		return ShareTitle{}, err
	}
	return ShareTitle{Title: row.Copy.Content.Title}, nil
}

func (s *Service) accepted(ctx context.Context, owner kernel.OwnerID, id string) (*Shared, error) {
	row, err := s.visible(ctx, s.d.Store, owner, id)
	if err != nil {
		return nil, err
	}
	if row.Recipient.State != sharingdomain.ShareAccepted {
		return nil, kernel.Forbidden("accept this share to open it").WithFix("choose sharingdomain.Accept this time or Always accept")
	}
	return row, nil
}

func missingShare(id string) error {
	return kernel.NotFound("nothing shared with you is %s", id)
}

// shared is the copy sent to owner with its recipient row, unless the copy
// was removed or is not theirs.
func (s *Service) shared(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*Shared, error) {
	c, err := r.GetCopy(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, missingShare(id)
	}
	if err != nil {
		return nil, err
	}
	rc, err := r.GetRecipient(ctx, id, owner)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, missingShare(id)
	}
	if err != nil {
		return nil, err
	}
	if c.Removed() || s.suspended(c.Owner) {
		return nil, missingShare(id)
	}
	return &Shared{Copy: *c, Recipient: *rc}, nil
}

// visible is a copy sent to owner that they can see; anything else is
// "not found", as a missing one is.
func (s *Service) visible(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*Shared, error) {
	row, err := s.shared(ctx, r, owner, id)
	if err != nil {
		return nil, err
	}
	if !row.Recipient.Visible() {
		return nil, missingShare(id)
	}
	return row, nil
}

// undoable is a copy sent to owner that can still be answered back: one
// they see, or one hidden by a decline or block that Undo brings back.
func (s *Service) undoable(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*Shared, error) {
	row, err := s.shared(ctx, r, owner, id)
	if err != nil {
		return nil, err
	}
	if !row.Recipient.Visible() && row.Recipient.Prev == "" {
		return nil, missingShare(id)
	}
	return row, nil
}
