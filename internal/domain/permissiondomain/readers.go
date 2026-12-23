// The read policy expressed as a set, for counting rather than checking one viewer.

package permissiondomain

// ReaderSet is the union of whole machines and individual sessions of one owner.
type ReaderSet struct {
	All      bool
	Machines []string
	Sessions []string
}

// Readers names the sessions Policy.Decide lets read a, before filtering out inactive sessions.
func Readers(a Artifact, level Level, s Setting, grants []Grant) ReaderSet {
	if a.Owner == "" || a.ID == "" || a.Unpublished {
		return ReaderSet{}
	}
	if s.ArtifactID != a.ID {
		s = Setting{}
	}
	var set ReaderSet
	rule := s.readRule(level, a)
	if rule.kind == RuleAllAgents {
		return ReaderSet{All: true}
	}
	if rule.kind == RuleMachine {
		set.Machines = append(set.Machines, rule.machineID)
	}
	if id := a.ownSession(); id != "" {
		set.Sessions = append(set.Sessions, id)
	}
	for _, g := range grants {
		machine, session := g.subject(a.Owner, a.ID)
		if machine != "" {
			set.Machines = append(set.Machines, machine)
		}
		if session != "" {
			set.Sessions = append(set.Sessions, session)
		}
	}
	return set
}
