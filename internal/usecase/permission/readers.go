package permission

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// readerWindow is how recently a session must have been used to count as a
// reader: older ones are finished work, not agents about to read.
const readerWindow = 30 * 24 * time.Hour

// Unpublished work shows who could read it once published again.
func (s *Service) readers(ctx context.Context, a permissiondomain.Artifact, level permissiondomain.Level,
	setting permissiondomain.Setting, grants []permissiondomain.Grant) (int, error) {
	a.Unpublished = false
	return s.sessions.CountActiveSessions(ctx, a.Owner, s.clock.Now().Add(-readerWindow), permissiondomain.Readers(a, level, setting, grants))
}
