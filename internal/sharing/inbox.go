package sharing

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Shared is Shared with you and the share requests, from one person or
// everyone (R39, R60, R64). A request shows who sent it and what kind of
// thing it is, never its title or content.
func (s *Service) Shared(ctx context.Context, owner kernel.OwnerID, from string) (spec.SharedList, error) {
	rows, err := s.store.ListShared(ctx, owner, kernel.OwnerID(from))
	if err != nil {
		return spec.SharedList{}, err
	}
	contacts, err := s.store.ListContacts(ctx, owner)
	if err != nil {
		return spec.SharedList{}, err
	}
	out := spec.SharedList{Items: make([]spec.SharedItem, 0, len(rows))}
	for i := range rows {
		if !rows[i].Recipient.Visible() {
			continue
		}
		item, err := s.item(ctx, &rows[i], contacts)
		if err != nil {
			return spec.SharedList{}, err
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

// item is one shared copy as its recipient sees it.
func (s *Service) item(ctx context.Context, row *Shared, contacts []Profile) (spec.SharedItem, error) {
	from, err := s.person(ctx, row.Copy.Owner, contacts)
	if err != nil {
		return spec.SharedItem{}, err
	}
	c, rc := &row.Copy, &row.Recipient
	it := spec.SharedItem{ID: c.ID, From: from, State: rc.State, Kind: c.Content.Kind, SentBy: c.SentBy,
		CreatedAt: kernel.Millis(rc.CreatedAt), UpdatedAt: kernel.Millis(c.UpdatedAt)}
	if rc.State == spec.ShareAccepted {
		it.Title, it.Version, it.Link = c.Content.Title, c.Content.Version, s.link(c)
	}
	return it, nil
}

// person is an account as others see it, flagged when it looks like one of
// the viewer's contacts (R74).
func (s *Service) person(ctx context.Context, id kernel.OwnerID, contacts []Profile) (spec.Person, error) {
	p, err := s.store.GetProfile(ctx, id)
	if err != nil {
		return spec.Person{}, err
	}
	return spec.Person{ID: string(p.Owner), Handle: p.Handle, Name: p.Name, Server: s.server(), LooksLike: LooksLike(p, contacts)}, nil
}

// SharedCopy is an accepted copy with its content; opening it is recorded,
// which a contact's sender sees as "Opened" (R72).
func (s *Service) SharedCopy(ctx context.Context, owner kernel.OwnerID, id string) (spec.SharedCopy, error) {
	row, err := s.accepted(ctx, owner, id)
	if err != nil {
		return spec.SharedCopy{}, err
	}
	if row.Recipient.OpenedAt.IsZero() {
		row.Recipient.Open(s.clock.Now())
		if err := s.store.UpdateRecipient(ctx, &row.Recipient); err != nil {
			return spec.SharedCopy{}, err
		}
	}
	contacts, err := s.store.ListContacts(ctx, owner)
	if err != nil {
		return spec.SharedCopy{}, err
	}
	item, err := s.item(ctx, row, contacts)
	if err != nil {
		return spec.SharedCopy{}, err
	}
	return spec.SharedCopy{Item: item, Content: viewable(&row.Copy), Origin: row.Copy.Origin}, nil
}

// SharedFile signs a link to a file of an accepted copy.
func (s *Service) SharedFile(ctx context.Context, owner kernel.OwnerID, id, sha256 string) (spec.FileURL, error) {
	row, err := s.accepted(ctx, owner, id)
	if err != nil {
		return spec.FileURL{}, err
	}
	return s.copyFile(ctx, &row.Copy, sha256)
}

// copyFile signs a link to one of the copy's files, and only those.
func (s *Service) copyFile(ctx context.Context, c *Copy, sha256 string) (spec.FileURL, error) {
	for _, a := range c.Content.Post.Attachments {
		if a.File != nil && a.File.SHA256 == sha256 {
			return s.files.DownloadURL(ctx, c.Owner, sha256)
		}
	}
	return spec.FileURL{}, kernel.NotFound("file not found")
}

// SharedTitle shows a request's title, only when asked (Show title, R60).
func (s *Service) SharedTitle(ctx context.Context, owner kernel.OwnerID, id string) (spec.ShareTitle, error) {
	row, err := s.visible(ctx, s.store, owner, id)
	if err != nil {
		return spec.ShareTitle{}, err
	}
	return spec.ShareTitle{Title: row.Copy.Content.Title}, nil
}

func (s *Service) accepted(ctx context.Context, owner kernel.OwnerID, id string) (*Shared, error) {
	row, err := s.visible(ctx, s.store, owner, id)
	if err != nil {
		return nil, err
	}
	if row.Recipient.State != spec.ShareAccepted {
		return nil, kernel.Forbidden("accept this share to open it").WithFix("choose Accept this time or Always accept")
	}
	return row, nil
}

// visible is a copy sent to owner that they can see; anything else is
// "not found", as a missing one is.
func (s *Service) visible(ctx context.Context, r Repo, owner kernel.OwnerID, id string) (*Shared, error) {
	missing := kernel.NotFound("nothing shared with you is %s", id)
	c, err := r.GetCopy(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, missing
	}
	if err != nil {
		return nil, err
	}
	rc, err := r.GetRecipient(ctx, id, owner)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, missing
	}
	if err != nil {
		return nil, err
	}
	if c.Removed() || !rc.Visible() && rc.Prev == "" {
		return nil, missing
	}
	return &Shared{Copy: *c, Recipient: *rc}, nil
}

// Decide answers a share request (R61). Always accept makes the sender a
// contact and accepts their other requests; Block and report blocks them,
// hides everything they sent and tells the admins (R71).
func (s *Service) Decide(ctx context.Context, owner kernel.OwnerID, id, decision string) (spec.SharedItem, error) {
	now := s.clock.Now()
	var row *Shared
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		var err error
		if row, err = s.visible(ctx, r, owner, id); err != nil {
			return err
		}
		if err := row.Recipient.Decide(decision, now); err != nil {
			return err
		}
		if err := r.UpdateRecipient(ctx, &row.Recipient); err != nil {
			return err
		}
		if err := s.follow(ctx, r, rec, row, decision, now); err != nil {
			return err
		}
		return rec.add(ctx, owner, spec.EventShareDecided, "", id, now)
	})
	if err != nil {
		return spec.SharedItem{}, err
	}
	return s.item(ctx, row, nil)
}

// follow does what an answer means for the sender's other shares.
func (s *Service) follow(ctx context.Context, r Repo, rec *recorder, row *Shared, decision string, now time.Time) error {
	owner, sender := row.Recipient.Person, row.Copy.Owner
	switch decision {
	case spec.ShareAcceptAlways:
		if err := r.AddContact(ctx, owner, sender, now); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, sender, row.Copy.ID, func(o *Recipient) {
			if o.State == spec.ShareRequest {
				o.Prev, o.State, o.UpdatedAt = o.State, spec.ShareAccepted, now
			}
		})
	case spec.ShareBlock:
		if err := r.AddBlock(ctx, owner, sender, now); err != nil {
			return err
		}
		rep := &Report{ID: kernel.NewID("rp"), Reporter: owner, Person: sender, CopyID: row.Copy.ID, Snapshot: row.Copy.Content, CreatedAt: now}
		if err := r.CreateShareReport(ctx, rep); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, sender, row.Copy.ID, func(o *Recipient) { o.Hide(now) })
	}
	return nil
}

// eachFrom changes every other share sender sent owner.
func (s *Service) eachFrom(ctx context.Context, r Repo, owner, sender kernel.OwnerID, except string, change func(*Recipient)) error {
	rows, err := r.ListShared(ctx, owner, sender)
	if err != nil {
		return err
	}
	for i := range rows {
		if rows[i].Copy.ID == except {
			continue
		}
		before := rows[i].Recipient
		change(&rows[i].Recipient)
		if rows[i].Recipient != before {
			if err := r.UpdateRecipient(ctx, &rows[i].Recipient); err != nil {
				return err
			}
		}
	}
	return nil
}

// Undo takes back the last answer to a share (R61): a block is lifted and
// what it hid comes back; always accept stops.
func (s *Service) Undo(ctx context.Context, owner kernel.OwnerID, id string) (spec.SharedItem, error) {
	now := s.clock.Now()
	var row *Shared
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		var err error
		if row, err = s.visible(ctx, r, owner, id); err != nil {
			return err
		}
		was := row.Recipient.State
		if err := row.Recipient.Undo(now); err != nil {
			return err
		}
		if err := r.UpdateRecipient(ctx, &row.Recipient); err != nil {
			return err
		}
		if err := s.unfollow(ctx, r, row, was, now); err != nil {
			return err
		}
		return rec.add(ctx, owner, spec.EventShareDecided, "", id, now)
	})
	if err != nil {
		return spec.SharedItem{}, err
	}
	return s.item(ctx, row, nil)
}

func (s *Service) unfollow(ctx context.Context, r Repo, row *Shared, was string, now time.Time) error {
	owner, sender := row.Recipient.Person, row.Copy.Owner
	switch was {
	case spec.ShareBlocked:
		if err := r.RemoveBlock(ctx, owner, sender); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, sender, row.Copy.ID, func(o *Recipient) {
			if o.State == spec.ShareBlocked && slices.Contains([]string{spec.ShareRequest, spec.ShareAccepted}, o.Prev) {
				o.State, o.Prev, o.UpdatedAt = o.Prev, "", now
			}
		})
	case spec.ShareAccepted:
		return r.RemoveContact(ctx, owner, sender)
	}
	return nil
}
