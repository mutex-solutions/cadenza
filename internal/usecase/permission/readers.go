package permission

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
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

// EditorSession is a session the owner lets edit an artifact it did not
// make: By is permissiondomain.EditGrant or EditSetting.
type EditorSession struct {
	SessionID      string
	Agent, Machine string
	By             string
}

// editors are the sessions the policy lets edit a, other than the one that
// made it: first those with a grant, then those the setting lets, the latest
// used first. Only sessions whose key still works count, so a list never
// offers one that can't take an answer. None is left out: the apps read a
// session that is missing here as one that can't edit any more. d holds the
// artifact's level, setting and grants.
func (s *Service) editors(ctx context.Context, a permissiondomain.Artifact, d permissiondomain.PolicyData) ([]EditorSession, error) {
	if !a.Editable || a.Unpublished {
		return nil, nil
	}
	var err error
	if d.AgentsEdit, err = s.store.GetAgentsEdit(ctx, a.Owner); err != nil {
		return nil, err
	}
	if d.Refused, err = s.store.EditRefusals(ctx, a.Owner, a.ID); err != nil {
		return nil, err
	}
	live, err := s.store.LiveSessions(ctx, a.Owner, s.clock.Now().Add(-accessdomain.SessionKeyIdleTTL))
	if err != nil {
		return nil, err
	}
	var granted, bySetting []EditorSession
	for _, v := range live {
		if a.Author == permissiondomain.AuthorAgent && v.SessionID == a.SessionID {
			continue
		}
		e := EditorSession{SessionID: v.SessionID, Agent: v.Agent, Machine: v.Machine}
		switch e.By = permissiondomain.NewPolicy(v.Viewer, d).EditBy(a); e.By {
		case permissiondomain.EditGrant:
			granted = append(granted, e)
		case permissiondomain.EditSetting:
			bySetting = append(bySetting, e)
		}
	}
	return append(granted, bySetting...), nil
}
