package library

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What the owner sends goes to the session it is for. When that session
// ended first (/clear, a new chat), its agent's next session would never hear
// of it: its own inbox is empty. So an empty inbox names the artifacts where
// something waits for another session of the same agent, and how to go on.
// Nothing moves: a session gets only what was sent to it. Once a later session
// asked its human something, it went on by itself, and the note ends.

// How many of the agent's latest sessions on the computer an empty inbox
// looks through, and how many artifacts it names.
const (
	maxLeftSessions = 50
	maxLeftNamed    = 3
)

// leftArtifact is an artifact with a reply another session has not read.
type leftArtifact struct{ id, title string }

// leftUnread finds the open artifacts that hold a reply nobody picked up for
// another session of a's agent, on its computer and in its folder or
// repository: one the session made or one it was let edit. Hidden work is not
// named.
func (s *Service) leftUnread(ctx context.Context, a Actor) ([]leftArtifact, error) {
	left, err := s.store.LeftUnread(ctx, a, maxLeftSessions)
	if err != nil {
		return nil, err
	}
	if len(left.Waiting) == 0 {
		return nil, nil
	}
	own, err := s.ownPlace(ctx, a, left.Sessions)
	if err != nil {
		return nil, err
	}
	held := heldElsewhere(a, own, left)
	if len(held) == 0 {
		return nil, nil
	}
	policy, err := s.policy(ctx, a, "")
	if err != nil {
		return nil, err
	}
	var out []leftArtifact
	for _, h := range held {
		if policy.Decide(h.Artifact) == permissiondomain.Unseen {
			continue
		}
		out = append(out, leftArtifact{id: h.Artifact.ID, title: h.Title})
		if len(out) == maxLeftNamed {
			break
		}
	}
	return out, nil
}

// heldElsewhere is the replies leftUnread names, before it is asked what the
// session may see: those for another session near this one, without what a
// later session already went on from. That session asked its human something
// after the reply was sent, near this one and near the one the reply was for;
// which question takes up which reply can't be known, so any does. An
// artifact is named once, the one changed last first.
func heldElsewhere(a Actor, own workplace, left LeftUnread) []LeftReply {
	slices.SortStableFunc(left.Waiting, func(x, y LeftReply) int { return y.ChangedAt.Compare(x.ChangedAt) })
	seen := map[string]bool{}
	var held []LeftReply
	for _, w := range left.Waiting {
		was := placeOf(w.For)
		if w.For.ID == a.SessionID || seen[w.Artifact.ID] || !own.near(was) {
			continue
		}
		if slices.ContainsFunc(left.Sessions, func(x LeftSession) bool {
			return x.StartedAt.After(w.For.StartedAt) && x.AskedAt.After(w.Sent) && own.near(placeOf(x)) && was.near(placeOf(x))
		}) {
			continue
		}
		seen[w.Artifact.ID] = true
		w.Artifact.Editable = w.Artifact.Author == permissiondomain.AuthorAgent ||
			w.Artifact.Author == permissiondomain.AuthorOwner && w.Kind == librarydomain.KindCanvas
		held = append(held, w)
	}
	return held
}

// ownPlace is where a's session works. It is one of the latest sessions,
// unless more than those started after it: then it is read by itself.
func (s *Service) ownPlace(ctx context.Context, a Actor, latest []LeftSession) (workplace, error) {
	for _, x := range latest {
		if x.ID == a.SessionID {
			return placeOf(x), nil
		}
	}
	if s.sessions == nil {
		return workplace{}, nil
	}
	as, err := s.sessions.Session(ctx, a.Owner, a.SessionID)
	if kernel.Is(err, kernel.KindNotFound) {
		return workplace{}, nil
	}
	if err != nil {
		return workplace{}, err
	}
	return workplace{cwd: as.Cwd, repo: as.Repo}, nil
}

func placeOf(s LeftSession) workplace { return workplace{cwd: s.Cwd, repo: s.Repo} }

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
