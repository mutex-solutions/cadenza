package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// DescribeShared is what a copy.shared notification says: who sent
// the copy and its title. The recipient sees it only once accepted, which
// is when the event is appended; a page that is off by now is not described. A copy is not an artifact, so ThreadID is
// left empty; the notification opens Shared with you.
func (s *Service) DescribeShared(ctx context.Context, recipient kernel.OwnerID, copyID string) (library.EventInfo, error) {
	row, err := s.visible(ctx, s.d.Store, recipient, copyID)
	if err != nil {
		return library.EventInfo{}, err
	}
	if err := s.checkOpens(&row.Copy); err != nil {
		return library.EventInfo{}, err
	}
	from, err := s.d.Store.GetProfile(ctx, row.Copy.Owner)
	if err != nil {
		return library.EventInfo{}, err
	}
	return library.EventInfo{Agent: library.PersonWho(from.Label(), from.Handle), Title: row.Copy.Content.Title}, nil
}

// PublishRequester is the agent session that made a publish or send request.
func (s *Service) PublishRequester(ctx context.Context, owner kernel.OwnerID, id string) (string, error) {
	req, err := s.d.Store.GetPublishRequest(ctx, owner, id)
	if err != nil {
		return "", err
	}
	if req.Status != sharingdomain.RequestOpen {
		return "", kernel.NotFound("the publish request is closed")
	}
	return req.SessionID, nil
}
