package library

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What the owner sends goes to the session it is for. When that session
// ended first (/clear, a new chat), its agent's next session would never hear
// of it: its own inbox is empty. So an empty inbox names the artifacts where
// something waits for another session of the same agent, and how to go on.
// Nothing moves: a session gets only what was sent to it. Once a later session
// asked its human something, it went on by itself, and the note ends.

// Limits of the search an empty inbox makes: sessions looked up, sessions
// asked for their unread replies, and artifacts named.
const (
	maxLeftLookups  = 32
	maxLeftSessions = 8
	maxLeftNamed    = 3
)

// leftArtifact is an artifact with a reply another session has not read.
type leftArtifact struct{ id, title string }

// leftReply is where a reply waits unread: the artifact, the session it is
// for, and when the latest such reply was sent.
type leftReply struct {
	t    *Thread
	from *accessdomain.AgentSession
	sent time.Time
}

// leftUnread finds the open artifacts of other sessions of a's agent, on its
// computer and in its folder or repository, that hold a reply nobody picked
// up. Hidden work is not named.
func (s *Service) leftUnread(ctx context.Context, a Actor) ([]leftArtifact, error) {
	held, err := s.heldElsewhere(ctx, a)
	if err != nil || len(held) == 0 {
		return nil, err
	}
	policy, err := s.policy(ctx, a, "")
	if err != nil {
		return nil, err
	}
	var out []leftArtifact
	for _, h := range held {
		t := h.t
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

// heldElsewhere is the replies leftUnread names, before it is asked what a
// may see.
func (s *Service) heldElsewhere(ctx context.Context, a Actor) ([]leftReply, error) {
	// Nearly every empty inbox ends here, after one read.
	if waits, err := s.store.UnreadForOthers(ctx, a.Owner, a.MachineID, a.SessionID); err != nil || !waits {
		return nil, err
	}
	rows, err := s.store.ListThreads(ctx, a.Owner, a.MachineID, false, maxAgentThreads)
	if err != nil {
		return nil, err
	}
	unread := unreadElsewhere{s: s, a: a, near: map[string]*accessdomain.AgentSession{}, bySession: map[string]map[string]time.Time{}}
	var held []leftReply
	for i := range rows {
		t := &rows[i].Thread
		if t.owns(a) || t.Author != permissiondomain.AuthorAgent || t.SessionID == "" {
			continue
		}
		sent, err := unread.in(ctx, t)
		if err != nil {
			return nil, err
		}
		if !sent.IsZero() {
			held = append(held, leftReply{t: t, from: unread.near[t.SessionID], sent: sent})
		}
	}
	return unread.notAskedAgain(ctx, held)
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
	near      map[string]*accessdomain.AgentSession // nil for one that isn't
	bySession map[string]map[string]time.Time
}

// notAskedAgain leaves out what a later session near a's already went on
// from: it asked its human something after the reply was sent. Which question
// takes up which reply can't be known, so any does.
func (u *unreadElsewhere) notAskedAgain(ctx context.Context, held []leftReply) ([]leftReply, error) {
	if len(held) == 0 {
		return nil, nil
	}
	first := held[0].sent
	for _, h := range held {
		if h.sent.Before(first) {
			first = h.sent
		}
	}
	asked, err := u.s.store.AskedSince(ctx, u.a, first)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(held, func(h leftReply) bool {
		return slices.ContainsFunc(asked, func(x AskingSession) bool {
			return x.CreatedAt.After(h.from.CreatedAt) && x.AskedAt.After(h.sent) && u.own.near(workplace{cwd: x.Cwd, repo: x.Repo})
		})
	}), nil
}

// in is when the latest reply in t that its session has not read was sent;
// zero for none.
func (u *unreadElsewhere) in(ctx context.Context, t *Thread) (time.Time, error) {
	if near, err := u.nearby(ctx, t.SessionID); err != nil || near == nil {
		return time.Time{}, err
	}
	in, asked := u.bySession[t.SessionID]
	if !asked {
		if len(u.bySession) == maxLeftSessions {
			return time.Time{}, nil
		}
		reps, err := u.s.store.Undelivered(ctx, u.a.Owner, t.SessionID, 0, 200)
		if err != nil {
			return time.Time{}, err
		}
		in = map[string]time.Time{}
		for i := range reps { // oldest first
			in[reps[i].ThreadID] = reps[i].CreatedAt
		}
		u.bySession[t.SessionID] = in
	}
	return in[t.ID], nil
}

// nearby is the session if it is an earlier one of a's agent that works where
// a does, else nil.
func (u *unreadElsewhere) nearby(ctx context.Context, sessionID string) (*accessdomain.AgentSession, error) {
	if near, known := u.near[sessionID]; known {
		return near, nil
	}
	if len(u.near) == maxLeftLookups {
		return nil, nil
	}
	if u.own == nil {
		own, err := u.workplace(ctx, u.a.SessionID)
		if err != nil {
			return nil, err
		}
		u.own = &own
	}
	as, err := u.s.sessions.Session(ctx, u.a.Owner, sessionID)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return nil, err
	}
	// A session that is gone from the list, or another agent's, is not this agent's earlier one.
	if err != nil || as.Agent != u.a.Agent || !u.own.near(workplace{cwd: as.Cwd, repo: as.Repo}) {
		as = nil
	}
	u.near[sessionID] = as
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
		"If it ended (a new chat, /clear) and you continue its work, read the artifact (`cadenza open <id>`), then ask your human again in a new " +
		"artifact: `cadenza ask \"…\" --why \"…\" --if-yes \"…\" --if-no \"…\"`, and say in it that the earlier session ended before it read what they sent."
}
