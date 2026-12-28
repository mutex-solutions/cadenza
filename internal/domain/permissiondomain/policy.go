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

// Policy is everything that decides what one agent session may read and
// edit: the level, the owner's settings, the grants that name the session or
// its machine, whether agents may edit each other's work, and the artifacts
// the owner refused the session to edit. It is loaded in one query and then
// answers for any number of artifacts, so a list costs the same as a single
// check.
type Policy struct {
	viewer     Viewer
	level      Level
	agentsEdit AgentsEdit
	settings   map[string]Setting
	grants     map[string][]Grant // by artifact id
	refused    map[string]bool    // by artifact id
	loaded     map[string]bool    // the artifacts it decides; nil for any
}

// PolicyData is what storage holds of a policy. It may hold more than one
// viewer needs: NewPolicy keeps that viewer's part.
type PolicyData struct {
	// For are the artifacts the rest was loaded for; the policy knows nothing
	// of others and calls them Unseen. Nil means the rest is complete.
	For        []string
	Level      Level
	AgentsEdit AgentsEdit
	Settings   []Setting
	Grants     []Grant
	// Refused are the requests to edit the owner said no to (Don't allow or
	// View only). They stand until the owner lets the session edit it.
	Refused []Refusal
}

// Refusal is the owner's no to one session editing one artifact.
type Refusal struct {
	ArtifactID string
	SessionID  string
}

// NewPolicy builds the policy for v. Settings and grants that are not v's
// owner's, or grants for someone else, are ignored, so a store that returns
// too much can only make the answer stricter.
func NewPolicy(v Viewer, d PolicyData) *Policy {
	p := &Policy{viewer: v, level: d.Level, agentsEdit: d.AgentsEdit, settings: map[string]Setting{}, grants: map[string][]Grant{},
		refused: map[string]bool{}}
	if d.For != nil {
		p.loaded = map[string]bool{}
		for _, id := range d.For {
			p.loaded[id] = true
		}
	}
	for _, s := range d.Settings {
		p.settings[s.ArtifactID] = s
	}
	for _, g := range d.Grants {
		if g.Covers(v, g.ArtifactID) {
			p.grants[g.ArtifactID] = append(p.grants[g.ArtifactID], g)
		}
	}
	for _, r := range d.Refused {
		if r.SessionID == v.SessionID {
			p.refused[r.ArtifactID] = true
		}
	}
	return p
}

// Knows reports whether the policy was loaded for the artifact.
func (p *Policy) Knows(artifactID string) bool {
	return p != nil && (p.loaded == nil || p.loaded[artifactID])
}

// Level is the access level the policy applies.
func (p *Policy) Level() Level { return p.level }

// Decide says what the policy's viewer may do with a. In order: another
// owner's artifact, or an unpublished one, is unseen; a session's own work
// and anything a grant covers are readable; an explicit rule replaces the
// level; a hidden artifact is never covered by the level; whatever is left
// is listed. An artifact the policy was not loaded for is unseen.
func (p *Policy) Decide(a Artifact) Decision {
	if !p.Knows(a.ID) {
		return Unseen
	}
	v := p.viewer
	if !v.Valid() || a.ID == "" || a.Owner != v.Owner || a.Unpublished {
		return Unseen
	}
	s := p.settings[a.ID]
	if a.Shared {
		return p.shared(a.ID, s)
	}
	if a.ownSession() == v.SessionID || p.granted(a.ID) || s.readRule(p.level, a).covers(v) {
		return Read
	}
	if s.Hidden {
		return Unseen
	}
	return Ask
}

// A member's narrower rule or Hidden beats even an earlier Allow. Otherwise
// a shared original needs its own Allow below Everything.
func (p *Policy) shared(id string, s Setting) Decision {
	if s.Hidden || !s.Rule.Follows() && s.Rule.Kind() != RuleAllAgents {
		return Unseen
	}
	if p.level == LevelEverything || p.granted(id) {
		return Read
	}
	return Ask
}

func (p *Policy) granted(artifactID string) bool {
	for _, g := range p.grants[artifactID] {
		if g.Covers(p.viewer, artifactID) {
			return true
		}
	}
	return false
}

// How the viewer's session comes to edit an artifact it did not make.
const (
	EditNo      = ""
	EditGrant   = "grant"   // the owner let this session edit it
	EditSetting = "setting" // the owner's agents may edit each other's work
)

// EditBy says whether the owner lets the viewer's session add versions to a,
// which it can read, and how. In order: a grant for that session decides, Can
// edit or Can view; then the owner's no to its request to edit; then the
// setting, for an agent's work only (the owner's canvas always needs a
// grant). Reading alone never gives it. Whether the session made a itself is
// the library's to know.
func (p *Policy) EditBy(a Artifact) string {
	if !a.Editable || p.Decide(a) != Read {
		return EditNo
	}
	for _, g := range p.grants[a.ID] {
		if g.Scope == ScopeSession && g.SubjectID == p.viewer.SessionID {
			if g.CanEdit {
				return EditGrant
			}
			return EditNo
		}
	}
	if p.agentsEdit == AgentsEditEachOther && a.Author == AuthorAgent && !p.refused[a.ID] {
		return EditSetting
	}
	return EditNo
}

// MayEdit reports whether the owner lets the viewer's session add versions
// to a (see EditBy).
func (p *Policy) MayEdit(a Artifact) bool { return p.EditBy(a) != EditNo }
