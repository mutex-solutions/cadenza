package sharingdomain

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// MaxOpenPerSession is how many publish requests one agent session may
// have waiting, as for access requests (R70).
const MaxOpenPerSession = 5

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
	case PublishAllow:
		r.Status = RequestAllowed
	case PublishDeny:
		r.Status = RequestDenied
	default:
		return kernel.Invalid("unknown answer %q", decision).WithFix("use %q or %q", PublishAllow, PublishDeny)
	}
	r.DecidedAt = now
	return nil
}

// CheckOpen refuses a new request from a session that has too many waiting.
func CheckOpen(open []PublishRequest, sessionID string) error {
	n := 0
	for _, o := range open {
		if o.SessionID == sessionID {
			n++
		}
	}
	if n >= MaxOpenPerSession {
		return kernel.Forbidden("you have %d publish requests waiting, the most for one session", MaxOpenPerSession).
			WithFix("wait for your human to answer them")
	}
	return nil
}
