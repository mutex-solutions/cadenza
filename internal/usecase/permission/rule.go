package permission

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Rule is who can read one artifact (R15, R17). The zero Rule follows the
// level; any other rule is the owner's explicit choice and replaces the
// level for that artifact, widening or narrowing it. Changing the level
// never touches it (R69).
type Rule struct {
	kind      string // "" for follow
	machineID string // for spec.RuleMachine
}

// FollowLevel is the default rule.
var FollowLevel = Rule{}

// NewRule checks a rule from the wire.
func NewRule(kind, machineID string) (Rule, error) {
	switch kind {
	case permissiondomain.RuleFollow, "":
		return FollowLevel, nil
	case permissiondomain.RuleOwnerOnly, permissiondomain.RuleAllAgents:
		return Rule{kind: kind}, nil
	case permissiondomain.RuleMachine:
		if machineID == "" {
			return Rule{}, kernel.Invalid("rule %q needs a machine", kind).WithFix("pass machine_id")
		}
		return Rule{kind: kind, machineID: machineID}, nil
	}
	return Rule{}, kernel.Invalid("unknown rule %q", kind).
		WithFix("use %q, %q, %q or %q", permissiondomain.RuleFollow, permissiondomain.RuleOwnerOnly, permissiondomain.RuleMachine, permissiondomain.RuleAllAgents)
}

// Kind is the rule's wire name.
func (r Rule) Kind() string {
	if r.kind == "" {
		return permissiondomain.RuleFollow
	}
	return r.kind
}

// MachineID is the machine a machine rule names, else "".
func (r Rule) MachineID() string { return r.machineID }

// Follows reports whether the level decides.
func (r Rule) Follows() bool { return r.kind == "" }

// covers reports whether an explicit rule lets v read. FollowLevel covers
// nobody by itself.
func (r Rule) covers(v Viewer) bool {
	switch r.kind {
	case permissiondomain.RuleAllAgents:
		return true
	case permissiondomain.RuleMachine:
		return r.machineID == v.MachineID
	}
	return false
}

// Setting is the owner's choice for one artifact: its rule and whether it is
// hidden from agents' lists. The zero Setting follows the level and is listed.
type Setting struct {
	ArtifactID string
	Rule       Rule
	// Hidden artifacts are not listed and not covered by the level, even
	// level 4; only an explicit rule or a grant opens them (R24a).
	Hidden    bool
	UpdatedAt time.Time
}

// IsDefault reports whether the setting is the same as having none; storage
// keeps only settings that differ.
func (s Setting) IsDefault() bool { return s.Rule.Follows() && !s.Hidden }
