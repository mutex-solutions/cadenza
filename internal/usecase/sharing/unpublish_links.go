package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// switchLinks closes every link on Unpublish (asked == nil), also a used one
// and one that is down, which it doesn't name: that can't be switched on now.
// On Publish again it opens only those named by Undo, and counts the others the
// owner has a switch for. Like Accept, it holds the artifact while reading and
// changing the links. A later Unpublish takes precedence over Undo.
func (s *Service) switchLinks(ctx context.Context, owner kernel.OwnerID, id string, asked map[string]bool) ([]string, int, error) {
	var closed []string
	off := 0
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		published, err := r.HoldPublished(ctx, owner, id)
		if err != nil {
			return err
		}
		if asked != nil && !published {
			return hiddenAgain()
		}
		links, err := lettingIn(ctx, r, owner, id)
		if err != nil {
			return err
		}
		now := s.d.Clock.Now()
		on := asked != nil
		for i := range links {
			l := &links[i]
			down := s.isDown(shareLinkPath + l.ID)
			if on {
				if l.Page.OffAt.IsZero() || down {
					continue
				}
				if !asked[l.ID] || l.Page.Ended(now) {
					off += switchesOf(l)
					continue
				}
			} else {
				if l.Page.Shut(now) {
					continue
				}
				if !down {
					closed = append(closed, l.ID)
				}
			}
			if err := s.switchLink(ctx, r, rec, l, on); err != nil {
				return err
			}
		}
		return nil
	})
	return closed, off, err
}

// lettingIn are the links that let people into an artifact: those the owner
// made, and those in emailed invitations that somebody came in by, for they let
// that person back in after they left. An invitation nobody used yet is a person
// in the owner's list, and stays.
func lettingIn(ctx context.Context, r Repo, owner kernel.OwnerID, id string) ([]sharingdomain.ShareLink, error) {
	links, err := r.ListShareLinks(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	mailed, err := r.ListMailedLinks(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	for i := range mailed {
		if mailed[i].UsedBy == "" {
			continue
		}
		l, err := r.GetShareLink(ctx, mailed[i].ID)
		if err != nil {
			return nil, err
		}
		links = append(links, *l)
	}
	return links, nil
}

// switchesOf is how many switches the owner has for l: none for the link in an
// invitation.
func switchesOf(l *sharingdomain.ShareLink) int {
	if l.SentToSealed != "" {
		return 0
	}
	return 1
}

func (s *Service) switchLink(ctx context.Context, r Repo, rec *recorder, l *sharingdomain.ShareLink, on bool) error {
	was := l.Page
	if err := l.Page.Set(sharingdomain.PageChange{On: &on}, s.d.Clock.Now()); err != nil {
		return err
	}
	if err := r.UpdateShareLink(ctx, l); err != nil {
		return err
	}
	did := changedHow(librarydomain.TraceLinkChanged, was, l.Page, false, false)
	return s.linkDone(ctx, r, rec, l, did)
}
