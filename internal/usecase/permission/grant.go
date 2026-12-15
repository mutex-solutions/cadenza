package permission

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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
	Origin     string // spec.OriginRequest, spec.OriginDirect or spec.OriginReply
	RequestID  string // the request it answers, for OriginRequest
	ReplyID    string // the reply the artifact was attached to, for OriginReply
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
	ReplyID    string
}

// NewGrant checks and makes a grant.
func NewGrant(g GrantSpec, now time.Time) (*Grant, error) {
	if g.Owner == "" || g.ArtifactID == "" {
		return nil, kernel.Invalid("a grant needs an artifact").WithFix("pass artifact_id")
	}
	if g.Scope != permissiondomain.ScopeSession && g.Scope != permissiondomain.ScopeMachine {
		return nil, kernel.Invalid("unknown grant scope %q", g.Scope).WithFix("use %q or %q", permissiondomain.ScopeSession, permissiondomain.ScopeMachine)
	}
	if g.SubjectID == "" {
		return nil, kernel.Invalid("a grant needs the %s it is for", g.Scope).WithFix("pass subject_id")
	}
	if err := checkOrigin(g); err != nil {
		return nil, err
	}
	return &Grant{ID: kernel.NewID("g"), Owner: g.Owner, ArtifactID: g.ArtifactID, Scope: g.Scope, SubjectID: g.SubjectID,
		Origin: g.Origin, RequestID: g.RequestID, ReplyID: g.ReplyID, CreatedAt: now}, nil
}

// checkOrigin checks where a grant came from: a reply grant names its reply.
func checkOrigin(g GrantSpec) error {
	switch g.Origin {
	case permissiondomain.OriginDirect, permissiondomain.OriginRequest:
		return nil
	case permissiondomain.OriginReply:
		if g.ReplyID == "" {
			return kernel.Invalid("a grant from a reply needs the reply")
		}
		return nil
	}
	return kernel.Invalid("unknown grant origin %q", g.Origin)
}

// Covers reports whether the grant lets v read artifactID.
func (g Grant) Covers(v Viewer, artifactID string) bool {
	if g.Owner != v.Owner || g.ArtifactID != artifactID || g.SubjectID == "" {
		return false
	}
	switch g.Scope {
	case permissiondomain.ScopeSession:
		return g.SubjectID == v.SessionID
	case permissiondomain.ScopeMachine:
		return g.SubjectID == v.MachineID
	}
	return false
}

// Wire is the grant as the API shows it.
func (g Grant) Wire() GrantView {
	return GrantView{ID: g.ID, ArtifactID: g.ArtifactID, Scope: g.Scope, SubjectID: g.SubjectID, Origin: g.Origin,
		RequestID: g.RequestID, ReplyID: g.ReplyID, CreatedAt: kernel.Millis(g.CreatedAt)}
}
