package permission

import (
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Level is what agents can read without asking, one setting per source (R6).
type Level int

// The four levels.
const (
	LevelOwnWork     Level = permissiondomain.LevelOwnWork
	LevelSameMachine Level = permissiondomain.LevelSameMachine
	LevelAllAgents   Level = permissiondomain.LevelAllAgents
	LevelEverything  Level = permissiondomain.LevelEverything
	// DefaultLevel is same machine: an agent there can already read the
	// machine's files, and it is how v0.1 behaves, so nothing changes on upgrade.
	DefaultLevel = LevelSameMachine
)

// ParseLevel checks a level from the wire.
func ParseLevel(n int) (Level, error) {
	l := Level(n)
	if l < LevelOwnWork || l > LevelEverything {
		return 0, kernel.Invalid("access level %d does not exist", n).
			WithFix("use 1 (own work), 2 (same machine), 3 (all agents' work) or 4 (everything)")
	}
	return l, nil
}

// covers reports whether the level alone lets v read a. Anything it doesn't
// recognise (another owner, an unknown author) is not covered.
func (l Level) covers(v Viewer, a Artifact) bool {
	if a.Owner != v.Owner {
		return false
	}
	agentWork := a.Author == AuthorAgent
	switch l {
	case LevelOwnWork:
		return a.ownWorkOf(v)
	case LevelSameMachine:
		return agentWork && a.MachineID != "" && a.MachineID == v.MachineID
	case LevelAllAgents:
		return agentWork
	case LevelEverything:
		return true
	}
	return false
}
