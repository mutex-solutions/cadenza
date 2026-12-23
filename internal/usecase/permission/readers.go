package permission

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// readerWindow is how recently a session must have been used to count as a
// reader: older ones are finished work, not agents about to read.
const readerWindow = 30 * 24 * time.Hour

// readers counts the agent sessions that can read a while it is published. It
// asks the policy an agent's own read goes through, once per session; the
// policy drops the grants that are not that session's.
func (s *Service) readers(ctx context.Context, a permissiondomain.Artifact, level permissiondomain.Level,
	settings []permissiondomain.Setting, grants []permissiondomain.Grant) (int, error) {
	active, err := s.sessions.ActiveSessions(ctx, a.Owner, s.clock.Now().Add(-readerWindow))
	if err != nil {
		return 0, err
	}
	a.Unpublished = false
	n := 0
	for _, v := range active {
		if permissiondomain.NewPolicy(v, level, settings, grants).Decide(a) == permissiondomain.Read {
			n++
		}
	}
	return n, nil
}
