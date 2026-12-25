package permissiondomain

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Grant is an explicit permission for one session, or every session on one
// machine, to read one artifact: the owner's yes to a request, or access
// given directly. Grants stay until the owner removes them; changing the
// level never does.
type Grant struct {
	ID         string
	Owner      kernel.OwnerID
	ArtifactID string
	Scope      string // spec.ScopeSession or spec.ScopeMachine
	SubjectID  string // the session or machine id
	Origin     string // spec.OriginRequest, spec.OriginDirect or spec.OriginReply
	RequestID  string // the request it answers, for OriginRequest
	ReplyID    string // the reply the artifact was attached to, for OriginReply
	CreatedAt  time.Time
	// CanEdit lets the session add versions too. Only a session's grant has
	// it: the owner allows one agent session, never a whole machine.
	CanEdit bool
}

// GrantSpec is what a new grant is for.
type GrantSpec struct {
	Owner      kernel.OwnerID
	ArtifactID string
	Scope      string
	SubjectID  string
	Origin     string
	RequestID  string
	ReplyID    string
	CanEdit    bool
}

// NewGrant checks and makes a grant.
func NewGrant(g GrantSpec, now time.Time) (*Grant, error) {
	if g.Owner == "" || g.ArtifactID == "" {
		return nil, kernel.Invalid("a grant needs an artifact").WithFix("pass artifact_id")
	}
	if g.Scope != ScopeSession && g.Scope != ScopeMachine {
		return nil, kernel.Invalid("unknown grant scope %q", g.Scope).WithFix("use %q or %q", ScopeSession, ScopeMachine)
	}
	if g.SubjectID == "" {
		return nil, kernel.Invalid("a grant needs the %s it is for", g.Scope).WithFix("pass subject_id")
	}
	if err := checkOrigin(g); err != nil {
		return nil, err
	}
	if g.CanEdit && (g.Scope != ScopeSession || g.Origin == OriginReply) {
		return nil, kernel.Invalid("only one agent session can be allowed to edit, not a whole computer").
			WithFix("use scope %q with the session's id", ScopeSession)
	}
	return &Grant{ID: kernel.NewID("g"), Owner: g.Owner, ArtifactID: g.ArtifactID, Scope: g.Scope, SubjectID: g.SubjectID,
		Origin: g.Origin, RequestID: g.RequestID, ReplyID: g.ReplyID, CreatedAt: now, CanEdit: g.CanEdit}, nil
}

// checkOrigin checks where a grant came from: a reply grant names its reply.
func checkOrigin(g GrantSpec) error {
	switch g.Origin {
	case OriginDirect, OriginRequest:
		return nil
	case OriginReply:
		if g.ReplyID == "" {
			return kernel.Invalid("a grant from a reply needs the reply")
		}
		return nil
	}
	return kernel.Invalid("unknown grant origin %q", g.Origin)
}

// Covers reports whether the grant lets v read artifactID.
func (g Grant) Covers(v Viewer, artifactID string) bool {
	machine, session := g.subject(v.Owner, artifactID)
	return machine != "" && machine == v.MachineID || session != "" && session == v.SessionID
}

func (g Grant) subject(owner kernel.OwnerID, artifactID string) (machine, session string) {
	if g.Owner == owner && g.ArtifactID == artifactID {
		switch g.Scope {
		case ScopeMachine:
			return g.SubjectID, ""
		case ScopeSession:
			return "", g.SubjectID
		}
	}
	return "", ""
}
