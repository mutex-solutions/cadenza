package permission

import (
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// Decision is what an agent may do with one artifact. The zero Decision is
// Unseen: anything the check does not positively allow is denied.
type Decision int

// The decisions.
const (
	// Unseen: hidden, another owner's or missing. Agents get "not found",
	// the same as for an id that doesn't exist (R9, R24a).
	Unseen Decision = iota
	// Ask: listed, so the agent sees it exists; reading needs a request (R24).
	Ask
	// Read: the agent may read it.
	Read
)

// String names the decision, for logs and test failures.
func (d Decision) String() string {
	switch d {
	case Ask:
		return "ask"
	case Read:
		return "read"
	}
	return "unseen"
}

// Policy is everything that decides what one agent session may read: the
// level, the owner's settings and the grants that name the session or its
// machine. It is loaded in one query and then answers for any number of
// artifacts, so a list costs the same as a single check.
type Policy struct {
	viewer   Viewer
	level    Level
	settings map[string]Setting
	grants   map[string][]Grant // by artifact id
}

// NewPolicy builds the policy for v. Settings and grants that are not v's
// owner's, or grants for someone else, are ignored, so a store that returns
// too much can only make the answer stricter.
func NewPolicy(v Viewer, level Level, settings []Setting, grants []Grant) *Policy {
	p := &Policy{viewer: v, level: level, settings: map[string]Setting{}, grants: map[string][]Grant{}}
	for _, s := range settings {
		p.settings[s.ArtifactID] = s
	}
	for _, g := range grants {
		if g.Covers(v, g.ArtifactID) {
			p.grants[g.ArtifactID] = append(p.grants[g.ArtifactID], g)
		}
	}
	return p
}

// Level is the access level the policy applies.
func (p *Policy) Level() Level { return p.level }

// Decide says what the policy's viewer may do with a. In order: another
// owner's artifact, or an unpublished one, is unseen; a session's own work and anything a grant
// covers are readable; an explicit rule replaces the level; a hidden
// artifact is never covered by the level; whatever is left is listed.
func (p *Policy) Decide(a Artifact) Decision {
	if p == nil {
		return Unseen
	}
	v := p.viewer
	if !v.valid() || a.ID == "" || a.Owner != v.Owner || a.Unpublished {
		return Unseen
	}
	if a.ownWorkOf(v) || p.granted(a.ID) {
		return Read
	}
	s := p.settings[a.ID]
	switch {
	case !s.Rule.Follows():
		if s.Rule.covers(v) {
			return Read
		}
	case !s.Hidden && p.level.covers(v, a):
		return Read
	}
	if s.Hidden {
		return Unseen
	}
	return Ask
}

// Adoptable reports whether the policy lets the viewer take over a, another
// session's thread (the same agent after /clear): it must see it, and the
// owner must not have hidden it or set it to "Only you". Those need the
// owner to lift the setting first.
func (p *Policy) Adoptable(a Artifact) bool {
	if p.Decide(a) == Unseen {
		return false
	}
	s := p.settings[a.ID]
	return !s.Hidden && s.Rule.Kind() != permissiondomain.RuleOwnerOnly
}

func (p *Policy) granted(artifactID string) bool {
	for _, g := range p.grants[artifactID] {
		if g.Covers(p.viewer, artifactID) {
			return true
		}
	}
	return false
}
