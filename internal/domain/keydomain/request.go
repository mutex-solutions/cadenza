package keydomain

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// RequestState is where a request for a key stands.
type RequestState string

// The states of a request. All but the last are open.
const (
	RequestWaiting  RequestState = "waiting"  // for the owner
	RequestSent     RequestState = "sent"     // answered; the helper hasn't fetched it
	RequestLive     RequestState = "live"     // the helper has it
	RequestStopping RequestState = "stopping" // the helper is to end it
	RequestClosed   RequestState = "closed"
)

// How a request ended, besides the reasons a helper gives (keywire.End…).
const (
	ResultRefused     = "refused"
	ResultExpired     = "expired"
	ResultCancelled   = "cancelled"   // its computer or session may no longer ask
	ResultReplaced    = "replaced"    // by a newer one
	ResultUnconfirmed = "unconfirmed" // the helper never said that it ended it
)

// lastReport is how long after the deadline a helper can still say how often
// the key was used.
const lastReport = time.Minute

// sealedSize is how many bytes every sealed answer has.
const sealedSize = 2160

// Request is one request for a key.
type Request struct {
	ID        string
	Owner     kernel.OwnerID
	MachineID string
	SessionID string
	HelperID  string
	// Key is the public key of the helper that asked. It stays that one's, so
	// the helper can end its request after it was removed.
	Key        string
	Body       string // as signed
	Sig        string
	AskedAt    time.Time
	Deadline   time.Time
	State      RequestState
	Result     string // once closed
	Warned     keywire.Admin
	AnsweredBy string // the sign-in that answered
	Uses       int
	Status     int // of the last reply
	// LastReportMissing: the helper had the key and never said how often it
	// was used.
	LastReportMissing bool
	Sealed            string // only while sent
	ClosedAt          time.Time
}

// NewRequest is the request r that helper h signed as body, from an agent's
// session. The caller has checked the signature and that h may ask.
func NewRequest(h *Helper, sessionID string, r keywire.Request, body, sig string) *Request {
	return &Request{ID: r.ID, Owner: h.Owner, MachineID: h.MachineID, SessionID: sessionID, HelperID: h.ID, Key: h.Key, Body: body, Sig: sig,
		AskedAt: time.Unix(r.Asked, 0).UTC(), Deadline: time.Unix(r.Deadline, 0).UTC(), State: RequestWaiting, Warned: h.Warned}
}

// Open reports whether the request isn't over.
func (q *Request) Open() bool { return q.State != RequestClosed }

// Settle brings the request to where it stands at now. h is its computer's
// helper; live says whether the session that asked still is.
func (q *Request) Settle(h *Helper, live bool, now time.Time) {
	allowed := h.State == HelperApproved && h.Key == q.Key
	late := !now.Before(q.Deadline)
	switch q.State {
	case RequestWaiting, RequestSent:
		switch {
		case late:
			q.close(h, ResultExpired, q.Deadline)
		case !allowed || !live:
			waiting := q.State == RequestWaiting
			q.close(h, ResultCancelled, now)
			// An agent can end its own session: that must not spare it the wait.
			if waiting && allowed {
				h.unanswered(now)
			}
		}
	case RequestLive, RequestStopping:
		switch {
		case !now.Before(q.Deadline.Add(lastReport)):
			q.close(h, ResultUnconfirmed, now)
		case late || !allowed || !live:
			q.State = RequestStopping
		}
	}
}

// close ends the request. When it was still waiting nobody answered it, and
// its computer waits; not so when the owner took the computer's leave to ask.
func (q *Request) close(h *Helper, result string, at time.Time) {
	if q.State == RequestWaiting && result != ResultCancelled {
		h.unanswered(at)
	}
	q.LastReportMissing = q.State == RequestLive || q.State == RequestStopping
	q.State, q.Result, q.Sealed, q.ClosedAt = RequestClosed, result, "", at
}

// Replace ends the request because its helper asks anew.
func (q *Request) Replace(h *Helper, now time.Time) { q.close(h, ResultReplaced, now) }

// Answer keeps the sealed key for the helper. seen is the strongest warning
// the person saw as they sent it: a stronger one has to be shown first.
func (q *Request) Answer(h *Helper, sealed string, seen keywire.Admin, signIn string) error {
	raw, err := keywire.FromBase64(sealed)
	if err != nil || len(raw) != sealedSize {
		return kernel.Invalid("this is not a sealed key")
	}
	if !IsWarning(seen) {
		return kernel.Invalid("say which warning was shown: no, unknown or yes")
	}
	switch {
	case q.State == RequestClosed:
		return over()
	case q.State != RequestWaiting:
		return answeredAlready()
	case keywire.Strongest(q.Warned, seen) != seen:
		return kernel.Conflict("the warning for this computer changed").WithReason(kernel.ReasonStale).
			WithFix("read the warning, then send the key again")
	}
	q.State, q.Sealed, q.AnsweredBy = RequestSent, sealed, signIn
	h.answered()
	return nil
}

// Refuse is the owner's no while nobody answered. It takes back no answer:
// another device may have given it a moment ago. Stop does that.
func (q *Request) Refuse(h *Helper, now time.Time) error {
	switch q.State {
	case RequestWaiting:
		q.close(h, ResultRefused, now)
		return nil
	case RequestClosed:
		return over()
	}
	return answeredAlready()
}

// Stop is Refuse, and also takes back a key that was sent and ends the use of
// one the helper has.
func (q *Request) Stop(h *Helper, now time.Time) error {
	switch q.State {
	case RequestLive, RequestStopping:
		q.State = RequestStopping
		return nil
	case RequestSent:
		q.close(h, ResultRefused, now)
		return nil
	}
	return q.Refuse(h, now)
}

// Check is the helper asking whether it may go on. It gives out the sealed
// key once, and never keeps it after that.
func (q *Request) Check(s keywire.Statement) (sealed string) {
	if !q.Open() {
		return ""
	}
	// Checks can overtake each other: only a higher count replaces both
	// numbers, and at the same count a reply is added, never taken away.
	if s.Uses > q.Uses || (s.Uses == q.Uses && q.Status == 0) {
		q.Uses, q.Status = s.Uses, s.Status
	}
	if q.State == RequestSent {
		sealed, q.Sealed, q.State = q.Sealed, "", RequestLive
	}
	return sealed
}

// End is the helper's last word: why the request is over and how often the
// key was used. After it nothing changes.
func (q *Request) End(h *Helper, s keywire.Statement, now time.Time) error {
	if !q.Open() {
		return nil
	}
	if s.Uses < q.Uses {
		return kernel.Invalid("the helper reported more uses than this before")
	}
	q.Uses, q.Status = s.Uses, s.Status
	q.close(h, s.Reason, now)
	q.LastReportMissing = false
	return nil
}

func over() error {
	return kernel.Conflict("this request is over").WithReason(kernel.ReasonClosed).WithFix("look at the request again")
}

func answeredAlready() error {
	return kernel.Conflict("this request was answered already").WithReason(kernel.ReasonJustAnswered).WithFix("look at the request again")
}
