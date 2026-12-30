package sharing

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// A link is reported by /l/<its id>: a report is stored and emailed, and the
// link's token must be in neither. A takedown closes the link, with whatever
// address it has; who came by it keeps the artifact.

// ReportShareLink is the path to report the link with this token by.
func (s *Service) ReportShareLink(ctx context.Context, token string) (string, error) {
	l, err := s.byShareToken(ctx, s.d.Store, token)
	if err != nil {
		return "", err
	}
	return shareLinkPath + l.ID, nil
}

func (s *Service) reportedLink(ctx context.Context, id string) (legal.Shown, error) {
	l, err := s.linkAt(ctx, shareLinkPath+id)
	if err != nil {
		return legal.Shown{}, err
	}
	if !l.DeletedAt.IsZero() {
		return legal.Shown{}, noSuchLink()
	}
	return legal.Shown{Owner: l.Owner, At: l.CreatedAt}, nil
}

// linkAt is the link a report names, nil when path is of something else.
func (s *Service) linkAt(ctx context.Context, path string) (*sharingdomain.ShareLink, error) {
	id, ok := strings.CutPrefix(path, shareLinkPath)
	if !ok {
		return nil, nil
	}
	if !kernel.HasPrefix(id, "sl") {
		return nil, noSuchLink()
	}
	return s.d.Store.GetShareLink(ctx, id)
}

// tellLinkDown tells the owner's apps that an admin took l down.
func (s *Service) tellLinkDown(ctx context.Context, l *sharingdomain.ShareLink, err error) (kernel.OwnerID, error) {
	if err != nil {
		return "", err
	}
	return l.Owner, s.tx(ctx, func(_ Repo, rec *recorder) error {
		return rec.add(ctx, l.Owner, sharingdomain.EventSharingChanged, l.ArtifactID, l.ID, s.d.Clock.Now())
	})
}
