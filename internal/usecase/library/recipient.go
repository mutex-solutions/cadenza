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
// made that version. When that session ended or can't edit any more, nothing
// is sent: the owner chooses a session that can. No session gets what was
// meant for another by itself, not even its agent's next one.

// AgentRef names an agent session for the owner's apps.
type AgentRef struct {
	SessionID string `json:"session_id"`
	Agent     string `json:"agent,omitempty"`
	Machine   string `json:"machine,omitempty"`
	// Ended: the session's key stopped working; it gets nothing more.
	Ended bool `json:"ended,omitempty"`
}

// recipient is the session a reply in t goes to: chosen when the owner named
// one, else wanted, the session that asked or made the version, while it can
// still edit; "" on a canvas for the owner's own versions. A version nobody
// is recorded for is its artifact's maker's. It is called with t locked, so
// a grant read here is not removed before the reply is stored.
func recipient(ctx context.Context, r Repo, t *Thread, now time.Time, wanted, chosen string) (string, error) {
	if chosen != "" {
		ok, err := writes(ctx, r, t, now, chosen)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", kernel.Invalid("agent session %s can't edit this artifact, so it can't get the reply", chosen).
				WithFix("choose the agent that made it or one with Can edit")
		}
		return chosen, nil
	}
	if wanted == "" {
		wanted = t.SessionID
	}
	if wanted == "" {
		return "", nil
	}
	ok, err := writes(ctx, r, t, now, wanted)
	if err != nil || ok {
		return wanted, err
	}
	return "", kernel.Conflict("the agent session this is for ended or can't edit the artifact any more, so nothing was sent").
		WithFix("choose another agent to send it to; an older app can't: update it (API: session_id of one of the artifact's editors)").WithArtifact(t.ID)
}

// liveSince is the moment a session must have been used after to be live at
// now: an unused key stops working.
func liveSince(now time.Time) time.Time { return now.Add(-accessdomain.SessionKeyIdleTTL) }

// writes reports whether the session can take a reply in t: it is live, and
// it made t or the owner lets it edit t.
func writes(ctx context.Context, r Repo, t *Thread, now time.Time, sessionID string) (bool, error) {
	ok, _, err := writesBy(ctx, r, t, now, sessionID)
	return ok, err
}

// writesBy is writes, and how the owner lets the session edit t
// (permissiondomain.EditBy); "" for the one that made it.
func writesBy(ctx context.Context, r Repo, t *Thread, now time.Time, sessionID string) (ok bool, by string, err error) {
	if !t.OwnerMade() && sessionID == t.SessionID {
		ok, err = r.SessionLiveSince(ctx, t.Owner, sessionID, liveSince(now))
		return ok, "", err
	}
	p, err := r.SessionPolicy(ctx, t.Owner, sessionID, t.ID, liveSince(now))
	if err != nil || p == nil {
		return false, "", err
	}
	by = p.EditBy(t.Artifact())
	return by != permissiondomain.EditNo, by, nil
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
	as, machine, err := x.s.sessions.SessionNamed(ctx, x.owner, sessionID)
	switch {
	case kernel.Is(err, kernel.KindNotFound):
	case err != nil:
		return nil, err
	default:
		ref.Agent, ref.Machine, ref.Ended = as.Agent, machine, !as.Usable(x.s.clock.Now())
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

// threadRefs names every session of one thread's posts, questions and replies with
// one read; a session not among them is gone, so ended.
func (s *Service) threadRefs(ctx context.Context, owner kernel.OwnerID, threadID string, posts []Post, qs []Question, reps []Reply) (*refs, error) {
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
	for i := range posts {
		gone(posts[i].SessionID)
	}
	for i := range qs {
		gone(qs[i].SessionID)
	}
	for i := range reps {
		gone(reps[i].SessionID)
	}
	return who, nil
}

// EditorMaker is how a session edits what it made. The other ways are the
// policy's: permissiondomain.EditGrant and EditSetting.
const EditorMaker = "maker"

// Editor is one agent session that can add versions to an artifact.
type Editor struct {
	AgentRef
	By string
}

// ArtifactAccess is who can read and edit one artifact.
type ArtifactAccess struct {
	permission.ArtifactAccess
	// Maker is the session that made an agent's artifact: it edits without
	// asking. Absent on the owner's own work.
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
	if acc.MadeBy != "" {
		// The permission context read the maker's session when it listed who can edit.
		if m := acc.Maker; m != nil {
			out.Maker = &AgentRef{SessionID: m.SessionID, Agent: m.Agent, Machine: m.Machine}
		} else if out.Maker, err = s.refs(owner).of(ctx, acc.MadeBy); err != nil {
			return ArtifactAccess{}, err
		}
		out.Editors = append(out.Editors, Editor{AgentRef: *out.Maker, By: EditorMaker})
	}
	for _, e := range acc.Editors {
		out.Editors = append(out.Editors, Editor{AgentRef: AgentRef{SessionID: e.SessionID, Agent: e.Agent, Machine: e.Machine}, By: e.By})
	}
	return out, nil
}
