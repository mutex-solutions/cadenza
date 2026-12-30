package keydomain

import (
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// RequestState is where a request for a key stands.
type RequestState string

// The states of a request. All but the last are open.
const (
	RequestWaiting RequestState = keywire.Waiting // for the owner
	RequestSent    RequestState = keywire.Sent    // answered; the computer hasn't fetched it
	RequestLive    RequestState = keywire.Live    // the computer has it and may start
	RequestClosed  RequestState = keywire.Closed
)

const (
	// quietFor is how long a request waits for the owner after its computer
	// last asked how it stands.
	quietFor = 30 * time.Second
	// pickupFor is how long a computer has to fetch an answer, and launchFor
	// how long after that its first start may come.
	pickupFor = time.Minute
	launchFor = time.Minute
	// codeFor is how long after it was given a one-time code can be used.
	codeFor = keywire.OTPUseSeconds * time.Second
)

// Request is one request for a key, and what was given for it.
type Request struct {
	ID        string
	Owner     kernel.OwnerID
	MachineID string
	SessionID string
	HelperID  string
	// Key is the public key of the identity that asked. It stays that one's:
	// a request outlives its identity.
	Key  string
	Body string // as signed; only this says what was asked
	Sig  string

	// Copies of what Body says.
	Name, Method, Site, Submit string
	Fields                     []keywire.Field

	State  RequestState
	Result string // once closed

	AskedAt  time.Time // by the server's clock, as all of these
	Deadline time.Time // for the owner's answer
	PolledAt time.Time // when its computer last asked while it waited
	GivenAt  time.Time
	PickedAt time.Time
	ClosedAt time.Time

	Duration   keywire.Duration // the one the owner chose
	ExpiresAt  time.Time        // of a key given for a time
	AnsweredBy string           // the sign-in that answered
	Sealed     string           // only while sent
}

// NewRequest is the request r that h signed as body, from an agent's session.
// The caller has checked the signature and that h may ask. The computer's
// clock can only shorten the time to answer.
func NewRequest(h *Helper, sessionID string, r keywire.Request, body, sig string, now time.Time) *Request {
	deadline := now.Add(time.Duration(r.Deadline-r.Asked) * time.Second)
	if signed := time.Unix(r.Deadline, 0).UTC(); signed.Before(deadline) {
		deadline = signed
	}
	return &Request{ID: r.ID, Owner: h.Owner, MachineID: h.MachineID, SessionID: sessionID, HelperID: h.ID, Key: h.Key, Body: body, Sig: sig,
		Name: r.Name, Method: r.Method, Site: r.Site, Submit: r.Submit, Fields: slices.Clone(r.Fields),
		AskedAt: now, PolledAt: now, Deadline: deadline, State: RequestWaiting}
}

// Same reports whether r asks for what this request waits for already: the
// same page, or for a program the same name.
func (q *Request) Same(r keywire.Request) bool {
	return q.State == RequestWaiting && q.Site == r.Site && (r.Site != "" || q.Name == r.Name)
}

// Open reports whether the request isn't over.
func (q *Request) Open() bool { return q.State != RequestClosed }

// code reports whether the answer is a one-time code.
func (q *Request) code() bool {
	return slices.ContainsFunc(q.Fields, func(f keywire.Field) bool { return f.Kind == keywire.OTP })
}

// passkey reports whether the owner signs in themselves: nothing is given.
func (q *Request) passkey() bool {
	return slices.ContainsFunc(q.Fields, func(f keywire.Field) bool { return f.Kind == keywire.Passkey })
}

// ends is when the open request is over by itself, and with what result.
func (q *Request) ends() (at time.Time, result string) {
	switch {
	case q.State == RequestWaiting:
		if quiet := q.PolledAt.Add(quietFor); quiet.Before(q.Deadline) {
			return quiet, keywire.Ended
		}
		return q.Deadline, keywire.Expired
	case q.code():
		return q.Until(), keywire.Expired
	case q.State == RequestSent:
		return q.GivenAt.Add(pickupFor), keywire.Lost
	case q.Duration == keywire.Once:
		return q.PickedAt.Add(launchFor), keywire.Expired
	}
	return q.ExpiresAt, keywire.Over
}

// Settle brings the request to where it stands at now. h is its computer's
// identity; live says whether the session that asked still is.
func (q *Request) Settle(h *Helper, live bool, now time.Time) {
	if !q.Open() {
		return
	}
	if at, result := q.ends(); !now.Before(at) {
		q.close(result, at)
		return
	}
	if !live || h.State != HelperApproved || h.Key != q.Key {
		q.cut(now)
	}
}

// cut ends the request because its computer or session may ask no more.
func (q *Request) cut(now time.Time) {
	if q.State == RequestWaiting {
		q.close(keywire.Ended, now)
	} else {
		q.close(keywire.Stopped, now)
	}
}

// close ends the request. Whatever ends it, the sealed answer goes.
func (q *Request) close(result string, at time.Time) {
	q.State, q.Result, q.Sealed, q.ClosedAt = RequestClosed, result, "", at
}

// Answer keeps the owner's sealed answer until its computer fetches it. The
// owner can shorten the requested time, never lengthen it.
func (q *Request) Answer(sealed string, d keywire.Duration, signIn string, now time.Time) error {
	switch q.State {
	case RequestWaiting:
	case RequestClosed:
		return over()
	default:
		return answeredAlready()
	}
	if q.passkey() {
		return kernel.Invalid("nothing is given for a passkey")
	}
	if raw, err := keywire.FromBase64(sealed); err != nil || len(raw) != keywire.SealedSize {
		return kernel.Invalid("this is not a sealed key")
	}
	asked, err := q.plan()
	if err != nil {
		return err
	}
	if !d.Valid() || d > asked.Duration {
		return kernel.Invalid("the agent didn't ask for this time")
	}
	q.State, q.Sealed, q.Duration, q.AnsweredBy, q.GivenAt = RequestSent, sealed, d, signIn, now
	if d != keywire.Once {
		start := q.AskedAt
		if signed := time.Unix(asked.Asked, 0).UTC(); signed.Before(start) {
			start = signed
		}
		q.ExpiresAt = start.Add(time.Duration(d) * time.Second)
	}
	return nil
}

// plan is what the computer signed.
func (q *Request) plan() (keywire.Request, error) {
	r, err := keywire.ParseRequest([]byte(q.Body))
	if err != nil {
		return r, kernel.Internal(err, "read a stored request for a key")
	}
	return r, nil
}

// Done is the owner saying that they signed in themselves, with a passkey. It
// proves nothing: the agent looks at its page again.
func (q *Request) Done(now time.Time) error {
	if !q.passkey() {
		return kernel.Invalid("this request waits for an answer")
	}
	if !q.Open() {
		return over()
	}
	q.close(keywire.Done, now)
	return nil
}

// Refuse is the owner's no while nobody answered. It takes back no answer:
// another device may have given it a moment ago. Stop does that.
func (q *Request) Refuse(now time.Time) error {
	switch q.State {
	case RequestWaiting:
		q.close(keywire.Refused, now)
		return nil
	case RequestClosed:
		return over()
	}
	return answeredAlready()
}

// Stop is Refuse, and also takes back a key that was given: no start after it
// is allowed.
func (q *Request) Stop(now time.Time) error {
	if q.State == RequestSent || q.State == RequestLive {
		q.close(keywire.Stopped, now)
		return nil
	}
	return q.Refuse(now)
}

// StopUsed ends the one use of a key given once, which has begun. Its computer
// hears of it when it checks, and ends the program.
func (q *Request) StopUsed() {
	if q.State == RequestClosed && q.Result == keywire.Consumed {
		q.Result = keywire.Stopped
	}
}

// Check is the computer asking how the request stands. It gives out the
// sealed answer once, and never keeps it after that.
func (q *Request) Check(now time.Time) (sealed string) {
	switch q.State {
	case RequestWaiting:
		q.PolledAt = now
	case RequestSent:
		sealed, q.Sealed, q.State, q.PickedAt = q.Sealed, "", RequestLive, now
	}
	return sealed
}

// Until is the end the computer needs for a timed key or a code.
func (q *Request) Until() time.Time {
	if q.code() {
		return q.GivenAt.Add(codeFor)
	}
	return q.ExpiresAt
}

// Remaining is how many whole seconds a given key is still good for: of one
// given for a time all of it, of one use the time to its start.
func (q *Request) Remaining(now time.Time) int64 {
	if q.State != RequestSent && q.State != RequestLive {
		return 0
	}
	at, _ := q.ends()
	return int64(at.Sub(now) / time.Second)
}

// End is the computer saying that it is done with the request. A request that
// is over stays as it ended.
func (q *Request) End(reason string, now time.Time) {
	if !q.Open() {
		return
	}
	result := keywire.Ended
	if q.State != RequestWaiting {
		switch reason {
		case keywire.EndLost:
			result = keywire.Lost
		case keywire.EndDeadline:
			_, result = q.ends()
		}
	}
	q.close(result, now)
}

func over() error {
	return kernel.Conflict("this request is over").WithReason(kernel.ReasonClosed).WithFix("look at the request again")
}

func answeredAlready() error {
	return kernel.Conflict("this request was answered already").WithReason(kernel.ReasonJustAnswered).WithFix("look at the request again")
}
