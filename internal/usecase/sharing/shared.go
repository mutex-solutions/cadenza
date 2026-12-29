package sharing

import (
	"cmp"
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// Shared is Shared with you and the share requests, from one person or
// everyone. A request shows who sent it and what kind of
// thing it is, never its title or content. One whose sender has no handle,
// since an admin took it away, waits until they have another.
func (s *Service) Shared(ctx context.Context, owner kernel.OwnerID, from string) (SharedList, error) {
	return s.received(ctx, owner, from, s.d.Store.ListShared)
}

// SharedWithPages is Shared with the public pages owner was told about.
func (s *Service) SharedWithPages(ctx context.Context, owner kernel.OwnerID, from string) (SharedList, error) {
	return s.received(ctx, owner, from, s.listBoth)
}

// lister is one page of what a person was sent, last received first.
type lister func(ctx context.Context, person, from kernel.OwnerID, after *SharedCursor, limit int) ([]SharedRow, error)

// listBoth is a lister of copies and pages together.
func (s *Service) listBoth(ctx context.Context, person, from kernel.OwnerID, after *SharedCursor, limit int) ([]SharedRow, error) {
	rows, err := s.d.Store.ListShared(ctx, person, from, after, limit)
	if err != nil {
		return nil, err
	}
	pages, err := s.d.Store.ListSharedPages(ctx, person, from, after, limit)
	if err != nil {
		return nil, err
	}
	rows = append(rows, pages...)
	slices.SortFunc(rows, func(a, b SharedRow) int {
		return cmp.Or(b.ReceivedAt.Compare(a.ReceivedAt), cmp.Compare(b.ID, a.ID))
	})
	return rows[:min(len(rows), limit)], nil
}

func (s *Service) received(ctx context.Context, owner kernel.OwnerID, from string, list lister) (SharedList, error) {
	v, err := s.viewer(ctx, owner)
	if err != nil {
		return SharedList{}, err
	}
	return s.receivedItems(ctx, owner, from, list, v)
}

func (s *Service) receivedItems(ctx context.Context, owner kernel.OwnerID, from string, list lister, v *viewer) (SharedList, error) {
	rows, err := s.inbox(ctx, owner, kernel.OwnerID(from), list)
	if err != nil {
		return SharedList{}, err
	}
	ids := make([]kernel.OwnerID, len(rows))
	for i := range rows {
		ids[i] = rows[i].Owner
	}
	if err := v.load(ctx, s.d.Store, ids); err != nil {
		return SharedList{}, err
	}
	out := SharedList{Items: make([]SharedItem, 0, len(rows))}
	for i := range rows {
		item, err := s.listItem(ctx, &rows[i], v)
		if err != nil {
			return SharedList{}, err
		}
		if item.State == sharingdomain.ShareRequest && item.From.Handle == "" && s.publicMode() {
			continue
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// maxShared is the most rows Shared with you lists.
const maxShared = 1000

// inbox reads up to maxShared rows, on past those of suspended senders and
// those an admin took down, so they never take the place of one that shows.
func (s *Service) inbox(ctx context.Context, owner, from kernel.OwnerID, list lister) ([]SharedRow, error) {
	var out []SharedRow
	var after *SharedCursor
	for {
		rows, err := list(ctx, owner, from, after, maxShared)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = rows[:0]
		}
		for i := range rows {
			if s.suspended(rows[i].Owner) || s.isDown(copyPath(rows[i].Audience, rows[i].Slug)) {
				continue
			}
			if out = append(out, rows[i]); len(out) == maxShared {
				return out, nil
			}
		}
		if len(rows) < maxShared {
			return out, nil
		}
		last := &rows[len(rows)-1]
		after = &SharedCursor{ReceivedAt: last.ReceivedAt, ID: last.ID}
	}
}

// item is a row as its person sees it. Only what they accepted and can open has
// a title and an address: a page that is off or has ended has neither.
func (s *Service) item(ctx context.Context, row *Shared, v *viewer) (SharedItem, error) {
	c, rc := &row.Copy, &row.Recipient
	return s.listItem(ctx, &SharedRow{ID: c.ID, Slug: c.Slug, Audience: c.Audience, Owner: c.Owner, Title: c.Content.Title, Kind: c.Content.Kind,
		State: rc.State, Version: c.Content.Version, UpdatedAt: c.UpdatedAt, ReceivedAt: rc.CreatedAt, Page: c.Page, IsPage: rc.Page}, v)
}

func (s *Service) listItem(ctx context.Context, row *SharedRow, v *viewer) (SharedItem, error) {
	from, err := s.person(ctx, row.Owner, v)
	if err != nil {
		return SharedItem{}, err
	}
	it := SharedItem{What: sharingdomain.ItemCopy, ID: row.ID, From: from, State: row.State, Kind: row.Kind,
		CreatedAt: kernel.Millis(row.ReceivedAt), UpdatedAt: kernel.Millis(row.UpdatedAt)}
	if row.IsPage {
		it.What = sharingdomain.ItemPage
	}
	c := Copy{Audience: row.Audience, Page: row.Page, Slug: row.Slug}
	if row.State == sharingdomain.ShareAccepted && s.checkOpens(&c) == nil {
		it.Title, it.Version, it.Link = row.Title, row.Version, s.link(ctx, &c)
	}
	return it, nil
}

// ownItem is item for the row's recipient.
func (s *Service) ownItem(ctx context.Context, row *Shared) (SharedItem, error) {
	v, err := s.viewer(ctx, row.Recipient.Person)
	if err != nil {
		return SharedItem{}, err
	}
	return s.item(ctx, row, v)
}

// person is an account as the viewer sees it.
func (s *Service) person(ctx context.Context, id kernel.OwnerID, v *viewer) (Person, error) {
	return v.lookup(ctx, s.d.Store, id)
}

// SharedCopy is an accepted copy with its content. Opening one from a contact
// is recorded, which its sender sees as "Opened".
func (s *Service) SharedCopy(ctx context.Context, owner kernel.OwnerID, id string) (SharedCopy, error) {
	row, err := s.accepted(ctx, s.d.Store, owner, id)
	if err != nil {
		return SharedCopy{}, err
	}
	v, err := s.viewer(ctx, owner)
	if err != nil {
		return SharedCopy{}, err
	}
	contact := slices.ContainsFunc(v.contacts, func(p sharingdomain.Profile) bool { return p.Owner == row.Copy.Owner })
	if contact && !row.Recipient.Page && row.Recipient.OpenedAt.IsZero() {
		if row, err = s.open(ctx, owner, id); err != nil {
			return SharedCopy{}, err
		}
	}
	item, err := s.item(ctx, row, v)
	if err != nil {
		return SharedCopy{}, err
	}
	return SharedCopy{Item: item, Content: s.viewable(&row.Copy), Origin: forRecipient(row.Copy.Origin)}, nil
}

// forRecipient is what a copy's recipient learns of its origin: the version
// and its time. The sender's server and the original's id there stay with the
// sender and the server that holds the copy, and a copy never says who made it.
func forRecipient(o CopyOrigin) CopyOrigin { return CopyOrigin{Version: o.Version, At: o.At} }

// open records the opening on the row as it is under the sender's lock, so
// an answer or Always accept that landed since it was read is kept.
func (s *Service) open(ctx context.Context, owner kernel.OwnerID, id string) (*Shared, error) {
	var row *Shared
	err := s.tx(ctx, func(r Repo, _ *recorder) error {
		var err error
		if err = lockSender(ctx, r, id); err != nil {
			return err
		}
		if row, err = s.accepted(ctx, r, owner, id); err != nil {
			return err
		}
		row.Recipient.Open(s.d.Clock.Now())
		return r.UpdateRecipient(ctx, &row.Recipient)
	})
	return row, err
}

// SharedFile signs a link to a file of an accepted copy, unless an admin took
// that file down.
func (s *Service) SharedFile(ctx context.Context, owner kernel.OwnerID, id, sha256 string) (files.FileURL, error) {
	row, err := s.accepted(ctx, s.d.Store, owner, id)
	if err != nil {
		return files.FileURL{}, err
	}
	return s.copyFile(ctx, &row.Copy, sha256)
}

// copyFile signs a link to one of the copy's files, and only those: an
// attached file, or one its filled templates refer to. It downloads under the
// name the copy gives it.
func (s *Service) copyFile(ctx context.Context, c *Copy, sha256 string) (files.FileURL, error) {
	name, ok := c.fileName(sha256)
	if !media.ValidSHA256(sha256) || !ok || s.fileDown(c, sha256) {
		return files.FileURL{}, kernel.NotFound("file not found")
	}
	return s.d.Files.DownloadURL(ctx, c.Owner, sha256, name)
}

// SharedTitle shows a request's title, only when asked (Show title).
func (s *Service) SharedTitle(ctx context.Context, owner kernel.OwnerID, id string) (ShareTitle, error) {
	row, err := s.visible(ctx, s.d.Store, owner, id)
	if err != nil {
		return ShareTitle{}, err
	}
	if err := s.checkOpens(&row.Copy); err != nil {
		return ShareTitle{}, err
	}
	return ShareTitle{Title: row.Copy.Content.Title}, nil
}

func (s *Service) accepted(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*Shared, error) {
	row, err := s.visible(ctx, r, owner, id)
	if err != nil {
		return nil, err
	}
	if row.Recipient.State != sharingdomain.ShareAccepted {
		return nil, kernel.Forbidden("accept this share to open it").WithFix("choose Accept once or Always accept")
	}
	return row, s.checkOpens(&row.Copy)
}

// checkOpens refuses a public page that is switched off or ended, which its
// readers can't open here either. Whoever accepted a copy by link keeps it:
// there the switch and the end are of the link.
func (s *Service) checkOpens(c *Copy) error {
	if c.Audience == sharingdomain.AudiencePublic && c.Page.Shut(s.d.Clock.Now()) {
		return errOff()
	}
	return nil
}

func missingShare() error {
	return kernel.NotFound("this isn't shared with you")
}

// shared is the copy sent to owner, or the page they were told about, with
// its recipient row, unless it was removed, was taken down by an admin or is
// not theirs.
func (s *Service) shared(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*Shared, error) {
	c, err := r.GetCopy(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, missingShare()
	}
	if err != nil {
		return nil, err
	}
	// These also look whether the account is suspended now: what the service
	// has in memory may still be from before.
	reader := r.GetOpenRecipient
	if c.Audience == sharingdomain.AudiencePublic {
		reader = r.GetOpenPageReader
	}
	rc, err := reader(ctx, id, owner)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, missingShare()
	}
	if err != nil {
		return nil, err
	}
	if c.Removed() || s.suspended(c.Owner) || s.TakenDown(c) {
		return nil, missingShare()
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
		return nil, missingShare()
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
		return nil, missingShare()
	}
	return row, nil
}
