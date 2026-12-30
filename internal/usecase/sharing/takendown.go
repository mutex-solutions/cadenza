package sharing

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/requestgroup"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// UseTakedowns sets what tells whether a link on this server was taken down
// after a report, so a copy you sent shows it. Call it before serving.
func (s *Service) UseTakedowns(down func(link string) bool) { s.down = down }

// TellTakenDown records that an admin took down the copy at path (/p/<slug>,
// /s/<slug> or one of its files) and returns the account it belongs to: the
// event notifies that account's apps.
func (s *Service) TellTakenDown(ctx context.Context, path string) (kernel.OwnerID, error) {
	if l, err := s.linkAt(ctx, path); l != nil || err != nil {
		return s.tellLinkDown(ctx, l, err)
	}
	c, err := s.copyAt(ctx, path)
	if err != nil {
		return "", err
	}
	now := s.d.Clock.Now()
	return c.Owner, s.tx(ctx, func(_ Repo, rec *recorder) error {
		return rec.add(ctx, c.Owner, eventlogdomain.EventCopyTakenDown, s.artifactHere(c), c.ID, now)
	})
}

// PageOwner is the account the copy or the link at path belongs to.
func (s *Service) PageOwner(ctx context.Context, path string) (kernel.OwnerID, error) {
	if l, err := s.linkAt(ctx, path); l != nil || err != nil {
		if err != nil {
			return "", err
		}
		return l.Owner, nil
	}
	if shared, ok := strings.CutPrefix(path, "/s/"); ok {
		slug, _, _ := strings.Cut(shared, "/")
		return s.sharedPageOwner(ctx, slug)
	}
	c, err := s.copyAt(ctx, path)
	if err != nil {
		return "", err
	}
	if c.Audience != sharingdomain.AudiencePublic {
		return "", noSuchPage()
	}
	return c.Owner, nil
}

// A shared address can name the copy itself or the link leading to it.
// Neither requires the page to be online to identify its owner.
func (s *Service) sharedPageOwner(ctx context.Context, slug string) (kernel.OwnerID, error) {
	if slug == "" || len(slug) > kernel.MaxIDBytes {
		return "", noSuchPage()
	}
	c, err := s.copyBySlug(ctx, slug)
	if err == nil && (c.Audience == sharingdomain.AudiencePerson || c.Audience == sharingdomain.AudienceLink) {
		return c.Owner, nil
	}
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return "", err
	}
	c, err = s.d.Store.GetCopyByToken(ctx, kernel.HashSecret(slug))
	if err != nil {
		return "", err
	}
	if c.Audience != sharingdomain.AudienceLink {
		return "", noSuchPage()
	}
	return c.Owner, nil
}

// copyAt is the copy at /p/<slug>, /s/<slug> or one of its files.
func (s *Service) copyAt(ctx context.Context, path string) (*Copy, error) {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) < 2 {
		return nil, kernel.NotFound("no such page")
	}
	return s.copyBySlug(ctx, parts[1])
}

// DescribeTakenDown explains a taken-down copy to the account it belongs to.
func (s *Service) DescribeTakenDown(ctx context.Context, owner kernel.OwnerID, copyID string) (library.EventInfo, error) {
	c, err := s.d.Store.GetCopy(ctx, copyID)
	if err == nil && (c.Owner != owner || !s.TakenDown(c)) {
		err = kernel.NotFound("no such copy")
	}
	if err != nil {
		return library.EventInfo{}, err
	}
	return library.EventInfo{ThreadID: s.artifactHere(c), Title: c.Content.Title}, nil
}

// artifactHere is the copy's original when it lives on this server; a copy
// another server published has none here.
func (s *Service) artifactHere(c *Copy) string {
	if s.isHere(c.Origin.Source) {
		return c.Origin.ArtifactID
	}
	return ""
}

// TakenDown reports whether an admin took down c's page after a report.
func (s *Service) TakenDown(c *Copy) bool { return s.isDown(c.path()) }

// isDown reports whether an admin took down path, an address on this server.
func (s *Service) isDown(path string) bool { return s.down != nil && s.down(s.d.BaseURL+path) }

// fileDown reports whether an admin took down a file of the copy, or the one
// that shows the same: a picture and its preview go together.
func (s *Service) fileDown(c *Copy, sha256 string) bool {
	down := func(sha string) bool { return sha != "" && s.isDown(c.path()+"/files/"+sha) }
	return down(sha256) || slices.ContainsFunc(copyFiles(c.Content), func(f media.FileRef) bool {
		return (f.SHA256 == sha256 || f.PreviewSHA256 == sha256) && (down(f.SHA256) || down(f.PreviewSHA256))
	})
}

// TellReaders tells the people the copy at path was sent to, and whoever sent
// it from here, that an admin took it, or one of its files, down or restored
// it, so what they have open is read again. It never notifies.
func (s *Service) TellReaders(ctx context.Context, path string) error {
	if l, err := s.linkAt(ctx, path); err != nil {
		return err
	} else if l != nil {
		return s.tellInvited(ctx, l)
	}
	c, err := s.copyAt(ctx, path)
	if err != nil {
		return err
	}
	return errors.Join(s.tellSender(ctx, c), s.TellReadersOfCopy(ctx, c.ID))
}

// tellInvited has the apps of who was mailed l and has not answered read their
// list again, also when they came in by it once and left. Who came by a link
// keeps the artifact, whatever becomes of it, and once l is restored has the
// role they missed.
func (s *Service) tellInvited(ctx context.Context, l *sharingdomain.ShareLink) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if l.SentToSealed != "" && l.UsedBy != "" {
			if err := s.raiseRestored(ctx, r, rec, l); err != nil {
				return err
			}
		}
		people, err := r.ListSharePeople(ctx, l.Owner, l.ArtifactID)
		if err != nil {
			return err
		}
		for i := range people {
			if people[i].LinkID == l.ID && people[i].State == librarydomain.ShareInvited {
				if err := tellMember(ctx, rec, people[i], s.d.Clock.Now()); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// tellSender has the apps of c's owner read again what they say of it, when it
// was sent from this server.
func (s *Service) tellSender(ctx context.Context, c *Copy) error {
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		sent, err := r.ListActiveSent(ctx, c.Owner, "")
		if err != nil {
			return err
		}
		for i := range sent {
			if o := &sent[i]; o.CopyID == c.ID || o.RemoteID == c.ID {
				return rec.add(ctx, o.Owner, sharingdomain.EventCopyChanged, o.ArtifactID, o.ID, s.d.Clock.Now())
			}
		}
		return nil
	})
}

// TellReadersOfCopy is TellReaders for the copy with this id, which an admin
// removed after a report.
func (s *Service) TellReadersOfCopy(ctx context.Context, copyID string) error {
	return s.tellReaders(ctx, func(r Repo) ([]sharingdomain.Recipient, error) { return r.ListRecipients(ctx, copyID) })
}

// TellReadersOf is TellReaders for every copy owner sent, and for the people in
// their artifacts: an admin suspended that account, which hides them all, or
// ended the suspension.
func (s *Service) TellReadersOf(ctx context.Context, owner kernel.OwnerID) error {
	err := s.tellReaders(ctx, func(r Repo) ([]sharingdomain.Recipient, error) { return r.ListReached(ctx, owner) })
	return errors.Join(err, s.tx(ctx, func(r Repo, rec *recorder) error { return tellMembers(ctx, r, rec, owner, "", s.d.Clock.Now()) }))
}

func (s *Service) tellReaders(ctx context.Context, list func(Repo) ([]sharingdomain.Recipient, error)) error {
	now := s.d.Clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		rcs, err := list(r)
		if err != nil {
			return err
		}
		for i := range rcs {
			if !rcs[i].Visible() {
				continue
			}
			if err := rec.add(ctx, rcs[i].Person, sharingdomain.EventSharedChanged, "", rcs[i].CopyID, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// takenDown marks a copy on this server an admin took down.
func (s *Service) takenDown(w SentCopy) SentCopy {
	if w.State != sharingdomain.CopyRemoved && s.linkDown(w.Link) {
		w.State = sharingdomain.CopyTakenDown
	}
	return w
}

// linkDown reports whether link is on this server and an admin took it down.
func (s *Service) linkDown(link string) bool { return s.down != nil && link != "" && s.down(link) }

// linkHere reports whether link is a page on this server, whose takedowns it knows.
func (s *Service) linkHere(link string) bool {
	return s.down != nil && strings.HasPrefix(link, s.d.BaseURL+"/")
}

// learnTakenDown keeps what the source of c said at look, for Share, and tells
// the owner's apps when that is news. An answer that a later look overtook is
// dropped. c then says what is kept. It is kept also when whoever asked is gone.
func (s *Service) learnTakenDown(ctx context.Context, c *sharingdomain.Sent, look *look, down bool) {
	look.keeping.Lock()
	defer look.keeping.Unlock()
	ctx = context.WithoutCancel(ctx)
	now, err := s.d.Store.GetSent(ctx, c.Owner, c.ID)
	if err != nil {
		c.TakenDown = down
		s.log.ErrorContext(ctx, "what a source said of a copy was not kept", "copy", c.ID, "taken_down", down, "error", err)
		return
	}
	if look.overtaken() || now.TakenDown == down {
		c.TakenDown = now.TakenDown
		return
	}
	c.TakenDown = down
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.SetSentTakenDown(ctx, c.Owner, c.ID, down); err != nil {
			return err
		}
		return rec.add(ctx, c.Owner, sharingdomain.EventCopyChanged, c.ArtifactID, c.ID, s.d.Clock.Now())
	})
	if err != nil {
		s.log.ErrorContext(ctx, "what a source said of a copy was not kept", "copy", c.ID, "taken_down", down, "error", err)
	}
}

// How long Share waits for the sources of copies that were taken down, and
// how many it asks at a time.
const (
	restoredCheck  = 3 * time.Second
	restoredAtOnce = 8
)

// askRestored asks the sources of the copies known to be down whether they
// still are, so one that was restored reads as before. A source that didn't
// answer in the last minute is not waited for again, and once the account's
// questions of this minute are spent a copy stays as last known.
func (s *Service) askRestored(ctx context.Context, sent []sharingdomain.Sent) {
	ctx, cancel := context.WithTimeout(ctx, restoredCheck)
	defer cancel()
	asking := requestgroup.Group{Cancel: cancel}
	free := make(chan struct{}, restoredAtOnce)
	for i := range sent {
		if c := &sent[i]; c.TakenDown && !c.Removed() {
			free <- struct{}{}
			asking.Go(func() { defer func() { <-free }(); s.askPage(s.automatic(ctx, c.Owner), c) })
		}
	}
	asking.Wait()
}
