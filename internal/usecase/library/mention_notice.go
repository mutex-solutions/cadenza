package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// MentionRef identifies an event for somebody already in the artifact.
const MentionRef = "mention"

// MentionAgent names the session that mentioned somebody. It need not be
// the session that made the artifact, and may since have gone away.
func (s *Service) MentionAgent(ctx context.Context, owner kernel.OwnerID, id string) (string, error) {
	a, err := s.sessions.Session(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return "An agent", nil
	}
	if err != nil {
		return "", err
	}
	return accessdomain.AgentLabel(a.Agent), nil
}
