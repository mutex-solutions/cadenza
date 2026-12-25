package permission

import (
	"context"
	"slices"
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
// artifact's level, setting, grants and what agents may edit. The live
// sessions are read only when one of them could edit, the owner's refusals
// only when the setting could let one; the maker's session comes back too
// when it was among those read.
func (s *Service) editors(ctx context.Context, a permissiondomain.Artifact, d permissiondomain.PolicyData) ([]EditorSession, *EditorSession, error) {
	if !a.Editable || a.Unpublished {
		return nil, nil, nil
	}
	bySetting := d.AgentsEdit == permissiondomain.AgentsEditEachOther && a.Author == permissiondomain.AuthorAgent
	if !bySetting && !slices.ContainsFunc(d.Grants, func(g permissiondomain.Grant) bool { return g.Scope == permissiondomain.ScopeSession && g.CanEdit }) {
		return nil, nil, nil
	}
	if bySetting {
		refused, err := s.store.EditRefusals(ctx, a.Owner, a.ID)
		if err != nil {
			return nil, nil, err
		}
		d.Refused = refused
	}
	return s.liveEditors(ctx, a, d)
}

// liveEditors goes through the live sessions for editors.
func (s *Service) liveEditors(ctx context.Context, a permissiondomain.Artifact, d permissiondomain.PolicyData) ([]EditorSession, *EditorSession, error) {
	now := s.clock.Now()
	live, err := s.store.LiveSessions(ctx, a.Owner, now.Add(-accessdomain.SessionKeyIdleTTL))
	if err != nil {
		return nil, nil, err
	}
	var maker *EditorSession
	var granted, set []EditorSession
	for _, v := range live {
		e := EditorSession{SessionID: v.SessionID, Agent: v.Agent, Machine: v.Machine}
		if a.Author == permissiondomain.AuthorAgent && v.SessionID == a.SessionID {
			// The list takes a session used exactly the idle time ago; its key no longer works.
			if now.Sub(v.LastUsedAt) < accessdomain.SessionKeyIdleTTL {
				maker = &e
			}
			continue
		}
		switch e.By = permissiondomain.NewPolicy(v.Viewer, d).EditBy(a); e.By {
		case permissiondomain.EditGrant:
			granted = append(granted, e)
		case permissiondomain.EditSetting:
			set = append(set, e)
		}
	}
	return append(granted, set...), maker, nil
}
