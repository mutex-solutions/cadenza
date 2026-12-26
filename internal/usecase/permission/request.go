package permission

import (
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Request limits, so a compromised machine can't flood the owner.
const (
	RequestTTL        = 24 * time.Hour
	MaxOpenPerSession = 5
	MaxOpenPerMachine = 20
	MaxReason         = kernel.MaxRequestReason
)

// Request is an agent session asking to read an artifact it can't read yet.
// There is at most one open request per session and artifact; asking again
// merges into it. A denied one answers every later ask until the owner
// changes access.
type Request struct {
	ID         string
	Owner      kernel.OwnerID
	ArtifactID string
	SessionID  string
	MachineID  string
	Reason     string // the agent's own, unverified words
	// WantsEdit: it asks to edit, not only to read.
	WantsEdit bool
	Status    string // spec.RequestOpen, RequestAllowed, RequestDenied or RequestExpired
	CreatedAt time.Time
	ExpiresAt time.Time
	DecidedAt *time.Time
}

// NewRequest makes an open request from v for artifactID.
func NewRequest(v permissiondomain.Viewer, artifactID, reason string, wantsEdit bool, now time.Time) (*Request, error) {
	if !v.Valid() || artifactID == "" {
		return nil, kernel.Invalid("an access request needs an agent session and an artifact")
	}
	reason = kernel.OneParagraph(reason)
	if n := utf8.RuneCountInString(reason); n > MaxReason {
		return nil, kernel.Invalid("the reason is too long (%d characters; the limit is %d)", n, MaxReason).
			WithFix("say in a sentence why you need it")
	}
	return &Request{ID: kernel.NewID("ar"), Owner: v.Owner, ArtifactID: artifactID, SessionID: v.SessionID, MachineID: v.MachineID,
		Reason: reason, WantsEdit: wantsEdit, Status: permissiondomain.RequestOpen, CreatedAt: now, ExpiresAt: now.Add(RequestTTL)}, nil
}

// StatusAt is the request's status at now: an open request past its expiry
// is expired.
func (r *Request) StatusAt(now time.Time) string {
	if r.Status == permissiondomain.RequestOpen && !now.Before(r.ExpiresAt) {
		return permissiondomain.RequestExpired
	}
	return r.Status
}

// AgentStatus is the request as the agent that made it sees it. A request to
// edit the owner answered with View only is denied here: the caller knows
// whether the agent can read.
func (r *Request) AgentStatus(now time.Time) string {
	switch r.StatusAt(now) {
	case permissiondomain.RequestAllowed:
		if r.WantsEdit {
			return permissiondomain.OpenEditable
		}
		return permissiondomain.OpenReadable
	case permissiondomain.RequestDenied:
		return permissiondomain.OpenDenied
	case permissiondomain.RequestExpired:
		return permissiondomain.OpenExpired
	}
	return permissiondomain.OpenWaiting
}

// Expire closes an open request that ran out, so a new one can take its place.
func (r *Request) Expire(now time.Time) bool {
	if r.StatusAt(now) != permissiondomain.RequestExpired || r.Status == permissiondomain.RequestExpired {
		return false
	}
	r.Status = permissiondomain.RequestExpired
	return true
}

// Outcome is what answering a request creates: a grant for an allow, a mute
// for a deny that mutes.
type Outcome struct {
	Grant *permissiondomain.Grant
	Mute  *Mute
}

// Decide answers the request. Only an open request can be answered.
func (r *Request) Decide(decision string, now time.Time) (Outcome, error) {
	if st := r.StatusAt(now); st != permissiondomain.RequestOpen {
		return Outcome{}, kernel.Conflict("the request is %s", st).WithFix("only open requests can be answered")
	}
	var out Outcome
	var err error
	switch decision {
	case permissiondomain.DecisionAllow, permissiondomain.DecisionAllowSession, permissiondomain.DecisionAllowEdit:
		if decision == permissiondomain.DecisionAllowEdit && !r.WantsEdit {
			return Outcome{}, kernel.Invalid("this request asks to read, not to edit").
				WithFix("use %q or %q; give editing from the artifact's access list", permissiondomain.DecisionAllow, permissiondomain.DecisionAllowSession)
		}
		scope, subject := permissiondomain.ScopeMachine, r.MachineID
		if decision != permissiondomain.DecisionAllow {
			scope, subject = permissiondomain.ScopeSession, r.SessionID
		}
		out.Grant, err = permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: r.Owner, ArtifactID: r.ArtifactID, Scope: scope, SubjectID: subject,
			Origin: permissiondomain.OriginRequest, RequestID: r.ID, CanEdit: decision == permissiondomain.DecisionAllowEdit}, now)
		r.Status = permissiondomain.RequestAllowed
		if r.WantsEdit && decision != permissiondomain.DecisionAllowEdit {
			// View only: reading is given, and the request to edit is
			// answered no, which stands like any no.
			r.Status = permissiondomain.RequestDenied
		}
	case permissiondomain.DecisionDeny:
		r.Status = permissiondomain.RequestDenied
	case permissiondomain.DecisionDenyMuteSession:
		out.Mute, err = NewMute(r.Owner, permissiondomain.ScopeSession, r.SessionID, now)
		r.Status = permissiondomain.RequestDenied
	case permissiondomain.DecisionDenyMuteMachine:
		out.Mute, err = NewMute(r.Owner, permissiondomain.ScopeMachine, r.MachineID, now)
		r.Status = permissiondomain.RequestDenied
	default:
		return Outcome{}, kernel.Invalid("unknown decision %q", decision).WithFix("use %q, %q, %q, %q, %q or %q",
			permissiondomain.DecisionAllow, permissiondomain.DecisionAllowSession, permissiondomain.DecisionAllowEdit, permissiondomain.DecisionDeny,
			permissiondomain.DecisionDenyMuteSession, permissiondomain.DecisionDenyMuteMachine)
	}
	if err != nil {
		return Outcome{}, err
	}
	r.DecidedAt = &now
	return out, nil
}

// Reopen undoes an answer: the request is open again until it expires. It
// returns the status it had.
func (r *Request) Reopen(now time.Time) (string, error) {
	was := r.Status
	if was != permissiondomain.RequestAllowed && was != permissiondomain.RequestDenied {
		return "", kernel.Conflict("the request is %s", r.StatusAt(now)).WithFix("only an answered request can be undone")
	}
	if !now.Before(r.ExpiresAt) {
		return "", kernel.Conflict("the request expired").WithFix("the agent can ask again")
	}
	r.Status, r.DecidedAt = permissiondomain.RequestOpen, nil
	return was, nil
}

// CheckLimits refuses a new request when the session or its machine already
// has as many open requests as allowed.
func CheckLimits(openForSession, openForMachine int) error {
	if openForSession >= MaxOpenPerSession {
		return kernel.Forbidden("this session already has %d access requests waiting (the limit is %d)", openForSession, MaxOpenPerSession).
			WithFix(limitFix)
	}
	if openForMachine >= MaxOpenPerMachine {
		return kernel.Forbidden("this machine already has %d access requests waiting (the limit is %d)", openForMachine, MaxOpenPerMachine).
			WithFix(limitFix)
	}
	return nil
}

// limitFix is what an agent at the request limit can do.
const limitFix = "carry on with what you can read (`cadenza list` marks it read); asking works again once the owner " +
	"answers a request or it expires after 24 hours"

// Wire is the request as the owner's apps show it.
func (r *Request) Wire(now time.Time, deniedAt time.Time) AccessRequest {
	out := AccessRequest{ID: r.ID, ArtifactID: r.ArtifactID, SessionID: r.SessionID, MachineID: r.MachineID, Wants: wants(r.WantsEdit),
		Reason: kernel.OneParagraph(r.Reason), Status: r.StatusAt(now), CreatedAt: kernel.Millis(r.CreatedAt), ExpiresAt: kernel.Millis(r.ExpiresAt)}
	if !deniedAt.IsZero() {
		out.DeniedAt = kernel.Millis(deniedAt)
	}
	return out
}

// Mute stops access requests from a session or a whole machine.
type Mute struct {
	ID        string
	Owner     kernel.OwnerID
	Scope     string // spec.ScopeSession or spec.ScopeMachine
	SubjectID string
	CreatedAt time.Time
}

// NewMute checks and makes a mute.
func NewMute(owner kernel.OwnerID, scope, subjectID string, now time.Time) (*Mute, error) {
	if scope != permissiondomain.ScopeSession && scope != permissiondomain.ScopeMachine {
		return nil, kernel.Invalid("unknown mute scope %q", scope)
	}
	if owner == "" || subjectID == "" {
		return nil, kernel.Invalid("a mute needs the %s it is for", scope)
	}
	return &Mute{ID: kernel.NewID("mu"), Owner: owner, Scope: scope, SubjectID: subjectID, CreatedAt: now}, nil
}

// Wire is the mute as the API shows it.
func (m Mute) Wire() MuteView {
	return MuteView{ID: m.ID, Scope: m.Scope, SubjectID: m.SubjectID, CreatedAt: kernel.Millis(m.CreatedAt)}
}

// What a request asks for.
const (
	WantsRead = "read"
	WantsEdit = "edit"
)

func wants(edit bool) string {
	if edit {
		return WantsEdit
	}
	return WantsRead
}
