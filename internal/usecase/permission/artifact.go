package permission

import (
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Author is who made an artifact.
type Author string

// The authors.
const (
	AuthorAgent Author = permissiondomain.AuthorAgent
	AuthorOwner Author = permissiondomain.AuthorOwner
)

// Artifact is what the check needs to know about an artifact. The library
// owns artifacts; it describes each one this way.
type Artifact struct {
	ID     string
	Owner  kernel.OwnerID
	Author Author
	// MachineID and SessionID are the machine and the session whose work it
	// is: the session that made the artifact, or continued it after /clear.
	MachineID string
	SessionID string
	// Unpublished: the owner took it back (or never published it). No
	// agent sees it, whatever the level, rules and grants say (R3, R5).
	Unpublished bool
}

// ownWorkOf reports whether a is the work of v's own session. A session
// always reads its own work: it has it already.
func (a Artifact) ownWorkOf(v Viewer) bool {
	return a.Owner == v.Owner && a.Author == AuthorAgent && a.SessionID != "" && a.SessionID == v.SessionID
}

// Viewer is an agent session that wants to read.
type Viewer struct {
	Owner     kernel.OwnerID
	MachineID string
	SessionID string
}

// valid reports whether the viewer is a whole agent session.
func (v Viewer) valid() bool { return v.Owner != "" && v.MachineID != "" && v.SessionID != "" }
