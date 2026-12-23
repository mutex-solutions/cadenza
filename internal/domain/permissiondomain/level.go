package permissiondomain

import (
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Level is what agents can read without asking, one setting per source.
type Level int

// DefaultLevel is same computer: an agent there can already read the
// machine's files, and it is how v0.1 behaves, so nothing changes on upgrade.
const DefaultLevel Level = LevelSameMachine

// ParseLevel checks a level from the wire.
func ParseLevel(n int) (Level, error) {
	l := Level(n)
	if l < LevelOwnWork || l > LevelEverything {
		return 0, kernel.Invalid("access level %d does not exist", n).
			WithFix("use 1 (own work), 2 (same computer), 3 (all agents' work) or 4 (everything)")
	}
	return l, nil
}

// readRule resolves the level only when the owner left the choice to it.
// A session always reads its own work, independently of this rule.
func (s Setting) readRule(l Level, a Artifact) Rule {
	if !s.Rule.Follows() {
		return s.Rule
	}
	if !s.Hidden {
		switch {
		case l == LevelEverything || l == LevelAllAgents && a.Author == AuthorAgent:
			return Rule{kind: RuleAllAgents}
		case l == LevelSameMachine && a.Author == AuthorAgent && a.MachineID != "":
			return Rule{kind: RuleMachine, machineID: a.MachineID}
		}
	}
	return Rule{kind: RuleOwnerOnly}
}
