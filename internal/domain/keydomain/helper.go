package keydomain

import (
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// HelperState is whether a computer may ask for keys.
type HelperState string

// The states of a computer.
const (
	HelperPending  HelperState = keywire.New // paired; the owner hasn't allowed it
	HelperApproved HelperState = keywire.Allowed
	HelperBlocked  HelperState = keywire.Blocked
	HelperNoMatch  HelperState = keywire.NoMatch // the owner saw different words
	HelperRemoved  HelperState = keywire.Removed
)

// maxApprovedBy is how many sign-ins are told of a computer's requests. The
// one that allowed it longest ago makes room.
const maxApprovedBy = 32

// Helper is the identity that uses keys on one computer. A computer has one.
type Helper struct {
	Owner     kernel.OwnerID
	MachineID string
	ID        string // the name of Key
	Key       string // its public key, as in messages
	Statement string // its newest statement of who it is, as signed
	Sig       string
	State     HelperState
	// Round goes up each time the owner takes the computer's leave to ask, or
	// the computer's eight words change, so an approval from before that is told
	// apart. It never goes back.
	Round int

	ApprovedBy []string // the sign-ins that allowed it and are told of requests
	CreatedAt  time.Time
	ChangedAt  time.Time
}

// Pair puts the identity that signed p on its computer. old is the computer's
// identity so far, or nil. barred says that the owner removed p's identity
// before. The caller has checked the signature, with p's key, and that p is
// about this account and computer. A computer whose words are other ones now,
// for another user or address, is new again: nobody has compared those yet.
func Pair(old *Helper, barred bool, p keywire.Pair, statement, sig string, now time.Time) (*Helper, error) {
	if barred {
		return nil, kernel.Conflict("your human removed this computer's identity for keys").WithReason(kernel.ReasonNotPaired).
			WithFix("pair this computer afresh, with a new identity")
	}
	key := keywire.Base64(p.Public)
	h := Helper{Owner: kernel.OwnerID(p.Account), MachineID: p.Machine, Round: 1, CreatedAt: now}
	switch {
	case old == nil, old.State == HelperRemoved:
		if old != nil { // its round stays with the computer
			h.Round, h.CreatedAt = old.Round, old.CreatedAt
		}
		h.ID, h.Key, h.State = p.Helper, key, HelperPending
	case old.Key != key:
		return nil, kernel.Conflict("this computer is paired with another identity").WithReason(kernel.ReasonPaired).
			WithFix("ask your human to remove the computer under keys in Cadenza's settings, then pair again")
	default:
		h = *old
		if said, err := keywire.ParsePair([]byte(old.Statement)); err != nil || keywire.Words(said) != keywire.Words(p) {
			h.Round++
			h.ApprovedBy = nil
			if h.State == HelperApproved {
				h.State = HelperPending
			}
		}
	}
	h.Statement, h.Sig, h.ChangedAt = statement, sig, now
	return &h, nil
}

// Approval is the owner allowing a computer.
type Approval struct {
	Helper string
	Round  int // of the row the person acted on

	Unblock bool // the person allows a blocked computer again
	SignIn  string
}

// Approve allows the computer. An ordinary approval never undoes a block or a
// removal, and none counts that is about an earlier round. After different
// words the person compares again, so an approval of that round counts.
func (h *Helper) Approve(a Approval, now time.Time) error {
	fits := h.State == HelperNoMatch
	if a.Unblock {
		fits = fits || h.State == HelperBlocked
	} else {
		fits = fits || h.State == HelperPending || h.State == HelperApproved
	}
	if !fits || a.Helper != h.ID || a.Round != h.Round {
		return changed()
	}
	h.State, h.ChangedAt = HelperApproved, now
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

// Block stops an allowed computer from asking. Blocking it again changes
// nothing.
func (h *Helper) Block(helper string, round int, now time.Time) error {
	return h.withdraw(HelperBlocked, h.State == HelperApproved, helper, round, now)
}

// NoMatch is the owner seeing other words than the computer shows. It stops a
// new or an allowed computer like a block.
func (h *Helper) NoMatch(helper string, round int, now time.Time) error {
	return h.withdraw(HelperNoMatch, h.State == HelperApproved || h.State == HelperPending, helper, round, now)
}

func (h *Helper) withdraw(to HelperState, fits bool, helper string, round int, now time.Time) error {
	if helper == h.ID && h.State == to {
		return nil // sent twice
	}
	if !fits || helper != h.ID || round != h.Round {
		return changed()
	}
	h.State, h.ChangedAt = to, now
	h.Round++
	return nil
}

// Remove takes the identity off the computer, for good. Removing it again
// changes nothing.
func (h *Helper) Remove(now time.Time) {
	if h.State != HelperRemoved {
		h.State, h.ChangedAt, h.ApprovedBy = HelperRemoved, now, nil
		h.Round++
	}
}

// MayAsk is nil while the owner allows the computer. h may be nil: a computer
// that never paired.
func (h *Helper) MayAsk() error {
	switch {
	case h != nil && h.State == HelperApproved:
		return nil
	case h != nil && (h.State == HelperBlocked || h.State == HelperNoMatch):
		return kernel.Conflict("your human stopped requests for keys from this computer").WithReason(kernel.ReasonBlocked).
			WithFix("carry on without the key; only your human can allow this computer again")
	}
	return kernel.Conflict("your human hasn't allowed this computer to ask for keys").WithReason(kernel.ReasonNotPaired).
		WithFix("ask your human to allow this computer under keys in Cadenza's settings")
}

func changed() error {
	return kernel.Conflict("this computer changed in the meantime").WithFix("look at it again, then decide")
}
