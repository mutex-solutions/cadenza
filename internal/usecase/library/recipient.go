package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Who gets what the owner sends, once several agents write to one artifact:
// an answer goes to the session that asked, a comment to the session that
// made that version. When that is another agent the owner let edit and it
// can't edit any more, nothing is sent: the owner chooses a session that can.
// What the artifact's own agent asked or made before it started again goes
// to the session that holds the artifact.

// AgentRef names an agent session for the owner's apps.
type AgentRef struct {
	SessionID string `json:"session_id"`
	Agent     string `json:"agent,omitempty"`
	Machine   string `json:"machine,omitempty"`
	// Ended: the session's key stopped working; it gets nothing more.
	Ended bool `json:"ended,omitempty"`
}

// wanted is who a reply is for by default: the session that asked or made
// the version, and whether the owner let that one edit (it is not of the
// agent that holds the artifact).
type wanted struct {
	session string
	byGrant bool
}

// recipient is the session a reply in t goes to: chosen when the owner named
// one, else the wanted one while it can still edit, else the session that
// holds t for what its own agent asked or made; "" on a canvas for the
// owner's own versions. It is called with t locked, so a grant read here is
// not removed before the reply is stored.
func recipient(ctx context.Context, r Repo, t *Thread, w wanted, chosen string) (string, error) {
	if chosen != "" {
		ok, err := writes(ctx, r, t, chosen)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", kernel.Invalid("agent session %s can't edit this artifact, so it can't get the reply", chosen).
				WithFix("choose the agent that made it or one with Can edit")
		}
		return chosen, nil
	}
	if w.session == "" || !w.byGrant {
		return t.SessionID, nil
	}
	ok, err := writes(ctx, r, t, w.session)
	if err != nil || ok {
		return w.session, err
	}
	return "", kernel.Conflict("the agent this is for can't edit the artifact any more, so nothing was sent").
		WithFix("choose another agent to send it to; an older app can't: update it (API: session_id of one of the artifact's editors)").WithArtifact(t.ID)
}

// writes reports whether the session holds t or the owner lets it edit t.
func writes(ctx context.Context, r Repo, t *Thread, sessionID string) (bool, error) {
	if !t.OwnerMade() && sessionID == t.SessionID {
		return true, nil
	}
	return r.MayEdit(ctx, t.Owner, t.ID, sessionID)
}

// refs looks agent sessions up once each, for one view.
type refs struct {
	s     *Service
	owner kernel.OwnerID
	seen  map[string]*AgentRef
}

func (s *Service) refs(owner kernel.OwnerID) *refs {
	return &refs{s: s, owner: owner, seen: map[string]*AgentRef{}}
}

// of names a session; nil for none. A session that is gone is ended.
func (x *refs) of(ctx context.Context, sessionID string) (*AgentRef, error) {
	if sessionID == "" {
		return nil, nil
	}
	if ref, ok := x.seen[sessionID]; ok {
		return ref, nil
	}
	if x.s.sessions == nil {
		return &AgentRef{SessionID: sessionID}, nil
	}
	ref := &AgentRef{SessionID: sessionID, Ended: true}
	as, err := x.s.sessions.Session(ctx, x.owner, sessionID)
	switch {
	case kernel.Is(err, kernel.KindNotFound):
	case err != nil:
		return nil, err
	default:
		ref.Agent, ref.Ended = as.Agent, !as.Usable(x.s.clock.Now())
		if ref.Machine, err = x.s.sessions.MachineName(ctx, x.owner, as.MachineID); err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return nil, err
		}
	}
	x.seen[sessionID] = ref
	return ref, nil
}

// SessionName is an agent session as a view names it.
type SessionName struct {
	ID, Agent, Machine string
	LastUsedAt         time.Time
	RevokedAt          *time.Time
}

// threadRefs names every session of one thread's questions and replies with
// one read; a session not among them is gone, so ended.
func (s *Service) threadRefs(ctx context.Context, owner kernel.OwnerID, threadID string, qs []Question, reps []Reply) (*refs, error) {
	who := s.refs(owner)
	names, err := s.store.ThreadSessions(ctx, owner, threadID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	for _, n := range names {
		as := accessdomain.AgentSession{LastUsedAt: n.LastUsedAt, RevokedAt: n.RevokedAt}
		who.seen[n.ID] = &AgentRef{SessionID: n.ID, Agent: n.Agent, Machine: n.Machine, Ended: !as.Usable(now)}
	}
	gone := func(id string) {
		if _, ok := who.seen[id]; !ok && id != "" {
			who.seen[id] = &AgentRef{SessionID: id, Ended: true}
		}
	}
	for i := range qs {
		gone(qs[i].SessionID)
	}
	for i := range reps {
		gone(reps[i].SessionID)
	}
	return who, nil
}

// How a session comes to edit an artifact.
const (
	EditorMaker = "maker" // it holds the artifact
	EditorGrant = "grant" // the owner let it
)

// Editor is one agent session that can add versions to an artifact.
type Editor struct {
	AgentRef
	By string
}

// ArtifactAccess is who can read and edit one artifact.
type ArtifactAccess struct {
	permission.ArtifactAccess
	// Maker is the session that holds an agent's artifact: it edits without
	// a grant. Absent on the owner's own work.
	Maker *AgentRef
	// Editors are all the sessions that can edit it now, the maker first:
	// the ones a reply can be sent to.
	Editors []Editor
}

// ArtifactAccess is the owner's view of who can read and edit an artifact.
func (s *Service) ArtifactAccess(ctx context.Context, owner kernel.OwnerID, id string) (ArtifactAccess, error) {
	acc, err := s.perms.ArtifactAccess(ctx, owner, id)
	if err != nil {
		return ArtifactAccess{}, err
	}
	out := ArtifactAccess{ArtifactAccess: acc, Editors: []Editor{}}
	t, err := s.store.GetThread(ctx, owner, id)
	if err != nil {
		return ArtifactAccess{}, err
	}
	who := s.refs(owner)
	if t.Author == permissiondomain.AuthorAgent {
		if out.Maker, err = who.of(ctx, t.SessionID); err != nil {
			return ArtifactAccess{}, err
		}
		out.Editors = append(out.Editors, Editor{AgentRef: *out.Maker, By: EditorMaker})
	}
	for _, g := range acc.Grants {
		if !g.CanEdit || out.Maker != nil && g.SubjectID == out.Maker.SessionID {
			continue
		}
		ref, err := who.of(ctx, g.SubjectID)
		if err != nil {
			return ArtifactAccess{}, err
		}
		out.Editors = append(out.Editors, Editor{AgentRef: *ref, By: EditorGrant})
	}
	return out, nil
}
