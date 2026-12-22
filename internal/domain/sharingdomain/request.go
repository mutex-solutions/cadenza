package sharingdomain

import (
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// MaxOpenPerSession is how many publish requests one agent session may
// have waiting, as for access requests.
const MaxOpenPerSession = 5

// PublishRequest is an agent asking its owner to publish or send something:
// reading never grants publishing, and every send to a person goes out under
// the owner's name.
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

// SameAsk says whether o asks for the same thing as r: the same artifact to
// the same host or person, whichever agent asked.
func (r *PublishRequest) SameAsk(o *PublishRequest) bool {
	return r.ArtifactID == o.ArtifactID && r.Dest == o.Dest && r.HostID == o.HostID && strings.EqualFold(r.To, o.To)
}

// Waiting says whether the owner has not answered yet (an allow whose copy
// is still going out counts as waiting).
func (r *PublishRequest) Waiting() bool {
	return r.Status == RequestOpen || r.Status == RequestPublishing
}

// CheckDecision validates the owner's answer to a publish request.
func CheckDecision(decision string) error {
	switch decision {
	case PublishAllow, PublishDeny:
		return nil
	}
	return kernel.Invalid("unknown answer %q", decision).WithFix("use %q or %q", PublishAllow, PublishDeny)
}

// Decide answers the request once.
func (r *PublishRequest) Decide(decision string, now time.Time) error {
	if err := CheckDecision(decision); err != nil {
		return err
	}
	if r.Status != RequestOpen {
		return kernel.Conflict("this request was already answered")
	}
	if decision == PublishAllow {
		r.Status = RequestAllowed
	} else {
		r.Status = RequestDenied
	}
	r.DecidedAt = now
	return nil
}

// ClaimAllow moves an open request to publishing before its side effect runs,
// so a concurrent answer cannot also win.
func (r *PublishRequest) ClaimAllow(now time.Time) error {
	if r.Status != RequestOpen {
		return kernel.Conflict("this request was already answered")
	}
	r.Status = RequestPublishing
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
