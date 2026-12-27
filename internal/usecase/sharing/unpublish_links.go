package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// switchLinks closes every link on Unpublish (asked == nil), also a used one
// and one that is down, which it doesn't name: that can't be switched on now.
// On Publish again it opens only those named by Undo. Like Accept, it holds the
// artifact while reading and changing the links. A later Unpublish takes
// precedence over Undo.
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
		links, err := r.ListShareLinks(ctx, owner, id)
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
					off++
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
