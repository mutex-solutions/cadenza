package sharing

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Statuses of a publish request.
const (
	RequestOpen    = "open"
	RequestAllowed = "allowed"
	RequestDenied  = "denied"
)

// PublishRequest is an agent asking its owner to publish or send something
// (R29, R41): reading never grants publishing, and every send to a person
// goes out under the owner's name.
type PublishRequest struct {
	ID         string
	Owner      kernel.OwnerID
	SessionID  string
	MachineID  string
	Agent      string
	ArtifactID string
	Dest       string
	HostID     string
	To         string
	Sync       bool
	Status     string
	CreatedAt  time.Time
	DecidedAt  time.Time
}

// Decide answers the request once.
func (r *PublishRequest) Decide(decision string, now time.Time) error {
	if r.Status != RequestOpen {
		return kernel.Conflict("this request was already answered")
	}
	switch decision {
	case spec.PublishAllow:
		r.Status = RequestAllowed
	case spec.PublishDeny:
		r.Status = RequestDenied
	default:
		return kernel.Invalid("unknown answer %q", decision).WithFix("use %q or %q", spec.PublishAllow, spec.PublishDeny)
	}
	r.DecidedAt = now
	return nil
}

// Wire is the request as the app shows it.
func (r *PublishRequest) Wire(host string) spec.PublishRequest {
	return spec.PublishRequest{ID: r.ID, ArtifactID: r.ArtifactID, SessionID: r.SessionID, MachineID: r.MachineID, Agent: r.Agent,
		Dest: r.Dest, HostID: r.HostID, Host: host, To: r.To, Sync: r.Sync, Status: r.Status, CreatedAt: kernel.Millis(r.CreatedAt)}
}
