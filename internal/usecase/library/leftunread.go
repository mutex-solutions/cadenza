package library

import (
	"context"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What the owner sends goes to the session it is for. When that session
// ended first (/clear, a new chat), its agent's next session would never hear
// of it: its own inbox is empty. So an empty inbox names the artifacts where
// something waits for another session of the same agent, and how to go on.
// Nothing moves: a session gets only what was sent to it.

// Limits of the search an empty inbox makes: sessions looked up, sessions
// asked for their unread replies, and artifacts named.
const (
	maxLeftLookups  = 32
	maxLeftSessions = 8
	maxLeftNamed    = 3
)

// leftArtifact is an artifact with a reply another session has not read.
type leftArtifact struct{ id, title string }

// leftUnread finds the open artifacts of other sessions of a's agent, on its
// computer and in its folder or repository, that hold a reply nobody picked
// up. Hidden work is not named.
func (s *Service) leftUnread(ctx context.Context, a Actor) ([]leftArtifact, error) {
	rows, err := s.store.ListThreads(ctx, a.Owner, a.MachineID, false, maxAgentThreads)
	if err != nil {
		return nil, err
	}
	unread := unreadElsewhere{s: s, a: a, near: map[string]bool{}, bySession: map[string]map[string]bool{}}
	var held []*Thread
	for i := range rows {
		t := &rows[i].Thread
		if t.owns(a) || t.Author != permissiondomain.AuthorAgent || t.SessionID == "" {
			continue
		}
		if has, err := unread.in(ctx, t); err != nil {
			return nil, err
		} else if has {
			held = append(held, t)
		}
	}
	if len(held) == 0 {
		return nil, nil
	}
	policy, err := s.policy(ctx, a, "")
	if err != nil {
		return nil, err
	}
	var out []leftArtifact
	for _, t := range held {
		if policy.Decide(t.Artifact()) == permissiondomain.Unseen {
			continue
		}
		out = append(out, leftArtifact{id: t.ID, title: t.Title})
		if len(out) == maxLeftNamed {
			break
		}
	}
	return out, nil
}

// workplace is where a session works; both are empty when it didn't say.
type workplace struct{ cwd, repo string }

// near reports whether two sessions work in the same folder or repository.
// One that didn't say where (over MCP) may be anywhere, so it is near.
func (w workplace) near(o workplace) bool {
	if w == (workplace{}) || o == (workplace{}) {
		return true
	}
	return w.repo != "" && w.repo == o.repo || w.cwd != "" && w.cwd == o.cwd
}

// unreadElsewhere asks each session of a's agent near a's once which
// artifacts hold a reply it has not read.
type unreadElsewhere struct {
	s         *Service
	a         Actor
	own       *workplace
	near      map[string]bool
	bySession map[string]map[string]bool
}

func (u *unreadElsewhere) in(ctx context.Context, t *Thread) (bool, error) {
	if near, err := u.isNear(ctx, t.SessionID); err != nil || !near {
		return false, err
	}
	in, asked := u.bySession[t.SessionID]
	if !asked {
		if len(u.bySession) == maxLeftSessions {
			return false, nil
		}
		reps, err := u.s.store.Undelivered(ctx, u.a.Owner, t.SessionID, 0, 200)
		if err != nil {
			return false, err
		}
		in = map[string]bool{}
		for i := range reps {
			in[reps[i].ThreadID] = true
		}
		u.bySession[t.SessionID] = in
	}
	return in[t.ID], nil
}

func (u *unreadElsewhere) isNear(ctx context.Context, sessionID string) (bool, error) {
	if near, known := u.near[sessionID]; known {
		return near, nil
	}
	if len(u.near) == maxLeftLookups {
		return false, nil
	}
	if u.own == nil {
		own, err := u.workplace(ctx, u.a.SessionID)
		if err != nil {
			return false, err
		}
		u.own = &own
	}
	as, err := u.s.sessions.Session(ctx, u.a.Owner, sessionID)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return false, err
	}
	// A session that is gone from the list, or another agent's, is not this agent's earlier one.
	u.near[sessionID] = err == nil && as.Agent == u.a.Agent && u.own.near(workplace{cwd: as.Cwd, repo: as.Repo})
	return u.near[sessionID], nil
}

func (u *unreadElsewhere) workplace(ctx context.Context, sessionID string) (workplace, error) {
	as, err := u.s.sessions.Session(ctx, u.a.Owner, sessionID)
	if kernel.Is(err, kernel.KindNotFound) {
		return workplace{}, nil
	}
	if err != nil {
		return workplace{}, err
	}
	return workplace{cwd: as.Cwd, repo: as.Repo}, nil
}

// withLeftUnread is an empty inbox's sentence, or, when something waits for
// another session, where it waits and how to go on without it. That session
// may still work, and this one may do something else entirely.
func withLeftUnread(step string, left []leftArtifact) string {
	if len(left) == 0 {
		return step
	}
	names := make([]string, len(left))
	for i, l := range left {
		names[i] = fmt.Sprintf("%s %q", l.id, l.title)
	}
	return "Nothing new for this session. Another session of yours has not read what your human sent in " + strings.Join(names, ", ") +
		"; that goes only to that session. If it may still be working, or this is not the work you continue, carry on. " +
		"If it ended (a new chat, /clear) and you continue its work, read the artifact with `cadenza open <id>`, then ask your human again " +
		"with `cadenza ask` and say why: the earlier session ended before it read what they sent. Over MCP these are the tools `open` and `ask`."
}
