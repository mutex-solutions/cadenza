package permissiondomain

// Decision is what an agent may do with one artifact. The zero Decision is
// Unseen: anything the check does not positively allow is denied.
type Decision int

// The decisions.
const (
	// Unseen: hidden, another owner's or missing. Agents get "not found",
	// the same as for an id that doesn't exist.
	Unseen Decision = iota
	// Ask: listed, so the agent sees it exists; reading needs a request.
	Ask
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
// owner's artifact, or an unpublished one, is unseen; a session's own work
// and anything a grant covers are readable; an explicit rule replaces the
// level; a hidden artifact is never covered by the level; whatever is left
// is listed.
func (p *Policy) Decide(a Artifact) Decision {
	if p == nil {
		return Unseen
	}
	v := p.viewer
	if !v.Valid() || a.ID == "" || a.Owner != v.Owner || a.Unpublished {
		return Unseen
	}
	s := p.settings[a.ID]
	if a.ownSession() == v.SessionID || p.granted(a.ID) || s.readRule(p.level, a).covers(v) {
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
	return !s.Hidden && s.Rule.Kind() != RuleOwnerOnly
}

func (p *Policy) granted(artifactID string) bool {
	for _, g := range p.grants[artifactID] {
		if g.Covers(p.viewer, artifactID) {
			return true
		}
	}
	return false
}

// MayEdit reports whether the owner lets the viewer's session add versions
// to a: a grant for that session with CanEdit, on an artifact it can see.
// Reading never gives it: no level, rule or other grant does. Whether the
// session made a itself is the library's to know.
func (p *Policy) MayEdit(a Artifact) bool {
	if !a.Editable || p.Decide(a) != Read {
		return false
	}
	for _, g := range p.grants[a.ID] {
		if g.CanEdit && g.Scope == ScopeSession && g.SubjectID == p.viewer.SessionID {
			return true
		}
	}
	return false
}

// Editable lists the artifacts a grant lets the viewer's session edit.
func (p *Policy) Editable() []string {
	var ids []string
	for id, gs := range p.grants {
		for _, g := range gs {
			if g.CanEdit && g.Scope == ScopeSession && g.SubjectID == p.viewer.SessionID {
				ids = append(ids, id)
				break
			}
		}
	}
	return ids
}
