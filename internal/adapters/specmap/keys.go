package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// KeyHelperListToSpec converts the owner's computers with a helper to the contract's.
func KeyHelperListToSpec(v []keyuse.HelperRow) spec.KeyHelperList {
	return spec.KeyHelperList{Helpers: mapSlice(v, func(h keyuse.HelperRow) spec.KeyHelperRow { return spec.KeyHelperRow(h) })}
}

// KeyRequestRowToSpec converts one request for a key to the contract's.
func KeyRequestRowToSpec(v keyuse.RequestRow) spec.KeyRequestRow { return spec.KeyRequestRow(v) }

// KeyRequestListToSpec converts the owner's requests for a key to the contract's.
func KeyRequestListToSpec(v []keyuse.RequestRow) spec.KeyRequestList {
	return spec.KeyRequestList{Requests: mapSlice(v, KeyRequestRowToSpec)}
}

// KeyWarnedToSpec converts where a helper or a request stands to the contract's.
func KeyWarnedToSpec(v keyuse.Warned) spec.KeyStateWarned { return spec.KeyStateWarned(v) }

// KeyStateToSpec converts a state to the contract's.
func KeyStateToSpec(state string) spec.KeyState { return spec.KeyState{State: state} }

// KeyApprovalFromSpec converts the contract's Approve to the use case's.
func KeyApprovalFromSpec(v spec.Approve) keyuse.Approval { return keyuse.Approval(v) }

// KeyAnswerFromSpec converts the contract's Answer to the use case's.
func KeyAnswerFromSpec(v spec.Answer) keyuse.Answer { return keyuse.Answer(v) }
