package library

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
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

// leftReply is where a reply waits unread: the artifact, when the session it
// is for started, and when the latest such reply was sent.
type leftReply struct {
	art     permissiondomain.Artifact
	title   string
	started time.Time
	sent    time.Time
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
		if policy.Decide(h.art) == permissiondomain.Unseen {
			continue
		}
		out = append(out, leftArtifact{id: h.art.ID, title: h.title})
		if len(out) == maxLeftNamed {
			break
		}
	}
	return out, nil
}

// heldElsewhere is the replies leftUnread names, before it is asked what a
// may see. One read brings the artifacts with their sessions; the limits of
// the search are counted here, in the order of the artifacts.
func (s *Service) heldElsewhere(ctx context.Context, a Actor) ([]leftReply, error) {
	rows, err := s.store.LeftUnread(ctx, a, maxAgentThreads)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	own := workplace{cwd: rows[0].OwnCwd, repo: rows[0].OwnRepo}
	near, asked := map[string]bool{}, map[string]bool{}
	var held []leftReply
	for _, c := range rows {
		is, known := near[c.SessionID]
		if !known {
			if len(near) == maxLeftLookups {
				continue
			}
			// A session that is gone, or another agent's, is not this agent's earlier one.
			is = c.Found && c.Agent == a.Agent && own.near(workplace{cwd: c.Cwd, repo: c.Repo})
			near[c.SessionID] = is
		}
		if !is {
			continue
		}
		if !asked[c.SessionID] {
			if len(asked) == maxLeftSessions {
				continue
			}
			asked[c.SessionID] = true
		}
		if c.Sent.IsZero() {
			continue
		}
		held = append(held, leftReply{title: c.Title, started: c.SessionCreatedAt, sent: c.Sent, art: permissiondomain.Artifact{ID: c.ThreadID,
			Owner: a.Owner, Author: permissiondomain.AuthorAgent, MachineID: a.MachineID, SessionID: c.SessionID, CreatedAt: c.CreatedAt,
			Unpublished: c.Unpublished, Editable: true}})
	}
	return s.notAskedAgain(ctx, a, own, held)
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

// notAskedAgain leaves out what a later session near a's already went on
// from: it asked its human something after the reply was sent. Which question
// takes up which reply can't be known, so any does.
func (s *Service) notAskedAgain(ctx context.Context, a Actor, own workplace, held []leftReply) ([]leftReply, error) {
	if len(held) == 0 {
		return nil, nil
	}
	first := held[0].sent
	for _, h := range held {
		if h.sent.Before(first) {
			first = h.sent
		}
	}
	asked, err := s.store.AskedSince(ctx, a, first)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(held, func(h leftReply) bool {
		return slices.ContainsFunc(asked, func(x AskingSession) bool {
			return x.CreatedAt.After(h.started) && x.AskedAt.After(h.sent) && own.near(workplace{cwd: x.Cwd, repo: x.Repo})
		})
	}), nil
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
