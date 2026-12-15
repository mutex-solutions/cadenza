package permission

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Grant is an explicit permission for one session, or every session on one
// machine, to read one artifact: the owner's yes to a request, or access
// given directly. Grants stay until the owner removes them; the level never
// does (R69).
type Grant struct {
	ID         string
	Owner      kernel.OwnerID
	ArtifactID string
	Scope      string // spec.ScopeSession or spec.ScopeMachine
	SubjectID  string // the session or machine id
	Origin     string // spec.OriginRequest or spec.OriginDirect
	RequestID  string // the request it answers, for OriginRequest
	CreatedAt  time.Time
}

// GrantSpec is what a new grant is for.
type GrantSpec struct {
	Owner      kernel.OwnerID
	ArtifactID string
	Scope      string
	SubjectID  string
	Origin     string
	RequestID  string
}

// NewGrant checks and makes a grant.
func NewGrant(g GrantSpec, now time.Time) (*Grant, error) {
	if g.Owner == "" || g.ArtifactID == "" {
		return nil, kernel.Invalid("a grant needs an artifact").WithFix("pass artifact_id")
	}
	if g.Scope != spec.ScopeSession && g.Scope != spec.ScopeMachine {
		return nil, kernel.Invalid("unknown grant scope %q", g.Scope).WithFix("use %q or %q", spec.ScopeSession, spec.ScopeMachine)
	}
	if g.SubjectID == "" {
		return nil, kernel.Invalid("a grant needs the %s it is for", g.Scope).WithFix("pass subject_id")
	}
	if g.Origin != spec.OriginDirect && g.Origin != spec.OriginRequest {
		return nil, kernel.Invalid("unknown grant origin %q", g.Origin)
	}
	return &Grant{ID: kernel.NewID("g"), Owner: g.Owner, ArtifactID: g.ArtifactID, Scope: g.Scope, SubjectID: g.SubjectID,
		Origin: g.Origin, RequestID: g.RequestID, CreatedAt: now}, nil
}

// Covers reports whether the grant lets v read artifactID.
func (g Grant) Covers(v Viewer, artifactID string) bool {
	if g.Owner != v.Owner || g.ArtifactID != artifactID || g.SubjectID == "" {
		return false
	}
	switch g.Scope {
	case spec.ScopeSession:
		return g.SubjectID == v.SessionID
	case spec.ScopeMachine:
		return g.SubjectID == v.MachineID
	}
	return false
}

// Wire is the grant as the API shows it.
func (g Grant) Wire() spec.Grant {
	return spec.Grant{ID: g.ID, ArtifactID: g.ArtifactID, Scope: g.Scope, SubjectID: g.SubjectID, Origin: g.Origin,
		RequestID: g.RequestID, CreatedAt: kernel.Millis(g.CreatedAt)}
}
