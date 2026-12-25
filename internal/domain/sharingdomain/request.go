package sharingdomain

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// MaxOpenPerSession is how many publish requests one agent session may
// have waiting, as for access requests.
const MaxOpenPerSession = 5

// MaxReason is the most characters an agent's reason may have, as for
// access requests.
const MaxReason = 500

// PublishRequest is an agent asking its owner to publish or send one version
// of something: reading never grants publishing, and every send to a person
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
	Sync       bool // the copy keeps up to date with the original
	// Version is the published version the agent asked about, then the one
	// the owner allowed. 0 on a request made before versions were kept.
	Version   int
	Reason    string // the agent's own, unverified words
	Status    string
	CreatedAt time.Time
	DecidedAt time.Time
}

// SamePlace says whether o is about the same artifact going to the same host
// or person as r, whichever agent asked.
func (r *PublishRequest) SamePlace(o *PublishRequest) bool {
	return r.ArtifactID == o.ArtifactID && r.Dest == o.Dest && r.HostID == o.HostID && Address(r.To) == Address(o.To)
}

// SameMode says whether o is for the same kind of copy as r: one that goes
// out once, or one that keeps up to date. The owner agrees to one of them.
func (r *PublishRequest) SameMode(o *PublishRequest) bool { return r.Sync == o.Sync }

// Covers says whether r, while it waits, already asks for what o asks: the
// same kind of copy for the same place, of the same version or a newer one
// that was asked about first. A request from before versions were kept
// covers any version, as it did then.
func (r *PublishRequest) Covers(o *PublishRequest) bool {
	return r.SamePlace(o) && r.SameMode(o) && (r.Version == 0 || r.Version >= o.Version)
}

// ShowsAll says whether an app that names no version showed its owner all
// there is to allow: a single copy of latest, the version the agent asked
// about. Such an app doesn't say that the work moved on, or that the copy
// keeps up to date.
func (r *PublishRequest) ShowsAll(latest int) bool { return !r.Sync && r.Version == latest }

// RefusedLast says whether the owner's newest answer among requests for one
// place is a no.
func RefusedLast(requests []PublishRequest) bool {
	var no, yes time.Time
	denied := false
	for _, r := range requests {
		switch {
		case r.Status == RequestDenied:
			denied = true
			if r.DecidedAt.After(no) {
				no = r.DecidedAt
			}
		case r.Status == RequestAllowed && r.DecidedAt.After(yes):
			yes = r.DecidedAt
		}
	}
	return denied && !yes.After(no)
}

// CleanReason is an agent's reason as a request keeps it: one paragraph, so
// blank lines can't push the owner's buttons off the screen.
func CleanReason(reason string) (string, error) {
	reason = strings.Join(strings.Fields(reason), " ")
	if n := utf8.RuneCountInString(reason); n > MaxReason {
		return "", kernel.Invalid("the reason is too long (%d characters; the limit is %d)", n, MaxReason).
			WithFix("say in a sentence why it should go there")
	}
	return reason, kernel.CheckText("the reason", reason, MaxReason*utf8.UTFMax)
}

// NewReason says whether repeat, the same ask as r, changes r's reason: only
// the session that asked may, because the owner reads it as that agent's words.
func (r *PublishRequest) NewReason(repeat *PublishRequest) bool {
	return r.Status == RequestOpen && r.SessionID == repeat.SessionID && (r.Version == 0 || r.Version == repeat.Version) && repeat.Reason != "" && repeat.Reason != r.Reason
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

// UndoWindow is how long the owner's no is kept from the agent, so that Undo
// comes before the agent hears it: a wait that ended can't be taken back. The
// apps show Undo for 5 to 6 seconds; the rest is for a slow network. Undo stays
// longer under the pointer or a screen reader, and after this long the apps say
// that the agent may have heard the no (NO_TOLD_AFTER_MS in app-state).
const UndoWindow = 10 * time.Second

// Undoable says whether the request was denied so recently that the agent is
// still told it waits.
func (r *PublishRequest) Undoable(now time.Time) bool {
	return r.Status == RequestDenied && now.Before(r.DecidedAt.Add(UndoWindow))
}

// CheckReopen says whether the owner's answer can be taken back: only a no,
// since a yes has sent the copy already.
func (r *PublishRequest) CheckReopen() error {
	switch r.Status {
	case RequestDenied:
		return nil
	case RequestAllowed, RequestPublishing:
		return kernel.Conflict("the copy is out already").WithFix("remove it in Share")
	}
	return kernel.Conflict("this request has no answer to undo")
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
