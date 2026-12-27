package keydomain

import (
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// HelperState is whether a computer's helper may ask for keys.
type HelperState string

// The states of a helper.
const (
	HelperPending  HelperState = "pending" // paired; the owner hasn't allowed it
	HelperApproved HelperState = "approved"
	HelperBlocked  HelperState = "blocked"
	HelperRemoved  HelperState = "removed" // kept, so that its warning is too
)

// maxApprovedBy is how many sign-ins are told of a computer's requests. The
// one that allowed it longest ago makes room.
const maxApprovedBy = 32

// waits is how long a computer waits after its first, second and every later
// request in a row that nobody answered.
var waits = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}

// Helper is the program on one computer that uses keys for its agents. A
// computer has one.
type Helper struct {
	Owner     kernel.OwnerID
	MachineID string
	ID        string // the name of Key
	Key       string // its public key, as in messages
	Statement string // its newest statement of who it is, as signed
	Sig       string
	State     HelperState
	// Round goes up each time the computer is blocked or removed, so an
	// approval from before that is told apart. It never goes back.
	Round int
	// Warned is the strongest warning seen for this helper. It never gets weaker.
	Warned     keywire.Admin
	ApprovedBy []string // the sign-ins that allowed it and are told of requests
	Unanswered int      // requests in a row that nobody answered
	RetryAt    time.Time
	CreatedAt  time.Time
	ChangedAt  time.Time
}

// Pair puts the helper that signed p on its computer. old is the computer's
// helper so far, or nil. The caller has checked the signature, with p's key,
// and that p is about this account and computer.
func Pair(old *Helper, owner kernel.OwnerID, p keywire.Pair, statement, sig string, now time.Time) (*Helper, error) {
	key := keywire.Base64(p.Public)
	if old == nil {
		return &Helper{Owner: owner, MachineID: p.Machine, ID: p.Helper, Key: key, Statement: statement, Sig: sig, State: HelperPending, Round: 1,
			Warned: keywire.AdminNo, CreatedAt: now, ChangedAt: now}, nil
	}
	h := *old
	if h.Key != key {
		if h.State != HelperRemoved {
			return nil, kernel.Conflict("this computer is paired with another helper").WithReason(kernel.ReasonPaired).
				WithFix("ask your human to remove the computer under keys in Cadenza's settings, then pair again")
		}
		// Another helper starts without the warning, but the computer keeps
		// its round and its waiting time.
		h.ID, h.Key, h.Warned = p.Helper, key, keywire.AdminNo
	}
	h.Statement, h.Sig, h.ChangedAt = statement, sig, now
	if h.State == HelperRemoved {
		h.State = HelperPending
	}
	return &h, nil
}

// Approval is the owner allowing a computer.
type Approval struct {
	Helper  string
	Round   int // of the row the person acted on
	Warn    keywire.Admin
	Unblock bool // the person allows a blocked computer again
	SignIn  string
}

// Approve allows the computer. An ordinary approval never undoes a block or a
// removal, and none counts that is about an earlier round.
func (h *Helper) Approve(a Approval, now time.Time) error {
	if !IsWarning(a.Warn) {
		return kernel.Invalid("say what is known about administrators on this computer: no, unknown or yes")
	}
	fits := h.State == HelperPending || h.State == HelperApproved
	if a.Unblock {
		fits = h.State == HelperBlocked
	}
	if !fits || a.Helper != h.ID || a.Round != h.Round {
		return changed()
	}
	h.State, h.ChangedAt = HelperApproved, now
	h.Warn(a.Warn)
	h.approvedBy(a.SignIn)
	return nil
}

func (h *Helper) approvedBy(signIn string) {
	if signIn == "" || slices.Contains(h.ApprovedBy, signIn) {
		return
	}
	all := append(slices.Clone(h.ApprovedBy), signIn)
	h.ApprovedBy = all[max(0, len(all)-maxApprovedBy):]
}

// Block stops the computer from asking. Blocking it again changes nothing.
func (h *Helper) Block(helper string, now time.Time) error {
	if helper != h.ID || (h.State != HelperApproved && h.State != HelperBlocked) {
		return changed()
	}
	if h.State != HelperBlocked {
		h.State, h.ChangedAt = HelperBlocked, now
		h.Round++
	}
	return nil
}

// Remove takes the helper off the computer. Its warning stays with it, for it
// may be paired again. Removing it again changes nothing.
func (h *Helper) Remove(now time.Time) {
	if h.State != HelperRemoved {
		h.State, h.ChangedAt, h.ApprovedBy = HelperRemoved, now, nil
		h.Round++
	}
}

// MayAsk is nil while the owner allows the computer. h may be nil: a computer
// without a helper.
func (h *Helper) MayAsk() error {
	switch {
	case h != nil && h.State == HelperApproved:
		return nil
	case h != nil && h.State == HelperBlocked:
		return kernel.Conflict("your human blocked requests for keys from this computer").WithReason(kernel.ReasonBlocked).
			WithFix("carry on without the key; only your human can allow this computer again")
	}
	return kernel.Conflict("your human hasn't allowed this computer to ask for keys").WithReason(kernel.ReasonNotPaired).
		WithFix("ask your human to allow this computer under keys in Cadenza's settings")
}

// Warn keeps w if it is stronger than what was seen before.
func (h *Helper) Warn(w keywire.Admin) { h.Warned = keywire.Strongest(h.Warned, w) }

// Waits is an error while the computer has to wait before it asks again.
func (h *Helper) Waits(now time.Time) error {
	if !now.Before(h.RetryAt) {
		return nil
	}
	e := kernel.RateLimited(h.RetryAt.Sub(now)).WithReason(kernel.ReasonTooMany)
	e.Msg = "the last request for a key from this computer got no answer"
	return e
}

// unanswered makes the computer wait, for a request that nobody answered and
// that was over at at.
func (h *Helper) unanswered(at time.Time) {
	h.RetryAt = at.Add(waits[min(h.Unanswered, len(waits)-1)])
	h.Unanswered = min(h.Unanswered+1, len(waits))
}

func (h *Helper) answered() { h.Unanswered, h.RetryAt = 0, time.Time{} }

// IsWarning reports whether w is one of the three warnings.
func IsWarning(w keywire.Admin) bool {
	return w == keywire.AdminNo || w == keywire.AdminUnknown || w == keywire.AdminYes
}

func changed() error {
	return kernel.Conflict("this computer changed in the meantime").WithFix("look at it again, then decide")
}
