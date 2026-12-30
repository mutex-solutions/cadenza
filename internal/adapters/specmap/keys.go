package specmap

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// KeyStateToSpec converts the use case's KeyState to the contract's.
func KeyStateToSpec(v keyuse.KeyState) spec.KeyState { return spec.KeyState(v) }

// KeyApprovalFromSpec converts the contract's Approve to the use case's.
func KeyApprovalFromSpec(v spec.Approve) keyuse.Approval { return keyuse.Approval(v) }

// KeyPairingFromSpec converts the contract's KeyHelperBlock to the use case's.
func KeyPairingFromSpec(v spec.KeyHelperBlock) keyuse.Pairing { return keyuse.Pairing(v) }

// KeyAnswerFromSpec converts the contract's Answer to the use case's.
func KeyAnswerFromSpec(v spec.Answer) keyuse.Answer {
	return keyuse.Answer{Sealed: v.Sealed, Duration: keywire.Duration(v.Duration)}
}

// KeyGrantsToSpec wraps a session's grants as the contract has them.
func KeyGrantsToSpec(v []keywire.Grant) keywire.Grants { return keywire.Grants{Grants: v} }

// KeyHelperListToSpec converts the account's computers to the contract's list.
func KeyHelperListToSpec(v []keyuse.HelperRow) spec.KeyHelperList {
	return spec.KeyHelperList{Helpers: append([]spec.KeyHelperRow{}, mapSlice(v, func(h keyuse.HelperRow) spec.KeyHelperRow {
		return spec.KeyHelperRow(h)
	})...)}
}

// KeyRequestListToSpec converts the account's requests to the contract's list.
func KeyRequestListToSpec(v []keyuse.RequestRow) spec.KeyRequestList {
	return spec.KeyRequestList{Requests: append([]spec.KeyRequestRow{}, mapSlice(v, KeyRequestToSpec)...)}
}

// KeyRequestToSpec converts the use case's RequestRow to the contract's.
func KeyRequestToSpec(v keyuse.RequestRow) spec.KeyRequestRow {
	return spec.KeyRequestRow{ID: v.ID, Machine: v.Machine, Name: v.Name, HelperID: v.HelperID, User: v.User, Gone: v.Gone, Removed: v.Removed, Request: v.Request, Sig: v.Sig,
		State: v.State, Result: v.Result, Mine: v.Mine, Asked: seconds(v.Asked), Given: seconds(v.Given), Duration: int64(v.Duration),
		Until: seconds(v.Until), Closed: seconds(v.Closed), Confirmed: v.Counts.Confirmed, Unknown: v.Counts.Unknown, DidNotRun: v.Counts.DidNotRun,
		Runs: append([]spec.KeyRun{}, mapSlice(v.Runs, keyRunToSpec)...)}
}

func keyRunToSpec(v keydomain.Run) spec.KeyRun {
	return spec.KeyRun{Attempt: v.Attempt, Kind: v.Kind, At: seconds(v.AuthorizedAt), Reported: seconds(v.ReportedAt), Launched: v.Launched,
		Result: v.Result, Code: v.Code, Argv: append([]string{}, v.Argv...), Program: v.Program, Folder: v.Folder, Cut: v.Cut, Reason: v.Reason, Submitted: v.Submitted}
}

// seconds is t as the messages about keys have it, 0 for none.
func seconds(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}
