package kernel

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Kind says what went wrong, independent of transport. The HTTP layer maps
// kinds to status codes and the CLI maps them to exit codes.
type Kind string

// The error kinds; each maps to one HTTP status and one CLI exit code.
const (
	KindInvalid      Kind = "invalid"      // the request is wrong; Fix says how to correct it
	KindNotFound     Kind = "not_found"    // the thing does not exist or is not visible to the caller
	KindConflict     Kind = "conflict"     // the thing is in a state that does not allow this
	KindUnauthorized Kind = "unauthorized" // no or bad credentials
	KindForbidden    Kind = "forbidden"    // credentials are fine but may not do this
	KindRateLimited  Kind = "rate_limited" // too many tries for now; RetryAfter says when to try again
	KindUnavailable  Kind = "unavailable"  // a dependency (database, storage, push) is down
	KindOutdated     Kind = "outdated"     // the client is older than the server accepts; Fix is the update command
	KindInternal     Kind = "internal"     // a bug
)

// Kinds is every error kind, in the order the error reference lists them.
var Kinds = []Kind{KindInvalid, KindNotFound, KindConflict, KindUnauthorized, KindForbidden, KindRateLimited, KindUnavailable, KindOutdated, KindInternal}

// ReasonNobody is a not_found because nobody has the handle a copy was sent
// to: the same send can't work later either.
const ReasonNobody = "nobody"

// ReasonNobodyTooOften is a rate_limited of sends to handles alone, after too
// many that nobody has: a send to an email still goes.
const ReasonNobodyTooOften = "nobody_too_often"

// ReasonNotUploaded is an invalid because a file's bytes aren't there, or no
// longer show who uploaded them: uploading it again and retrying helps.
const ReasonNotUploaded = "not_uploaded"

// ReasonDeleted is a not_found of a wait because the owner deleted the
// artifact. They may undo that at once, so asking once more a little later
// tells whether they meant it.
const ReasonDeleted = "deleted"

// ReasonHandleNotFree is a conflict because a handle is taken, kept, reserved
// or looks like another: the answer never says which.
const ReasonHandleNotFree = "handle_not_free"

// ReasonHandleChanged is a conflict because the app showed the person a
// handle that isn't theirs any more: nothing was sent.
const ReasonHandleChanged = "handle_changed"

// ReasonHandleTooSoon is a conflict because a handle changed not long ago.
const ReasonHandleTooSoon = "handle_too_soon"

// ReasonOff is a not_found because the owner switched the link off or its end
// passed: it may work again.
const ReasonOff = "off"

// ReasonExpired is a not_found because the end of an invitation passed. Only
// whoever has its link hears it.
const ReasonExpired = "expired"

// ReasonOldHost is a conflict because the server that holds a page is too old
// to end it, switch it off or give it a new address.
const ReasonOldHost = "old_host"

// ReasonUsed is a conflict because a link for one person was accepted by
// somebody already, and a not_found because an invitation to the server was.
const ReasonUsed = "used"

// ReasonTooMany is an invalid because there are as many as allowed.
const ReasonTooMany = "too_many"

// ReasonOtherAddress is a forbidden because an invite went to another email
// address than the account's.
const ReasonOtherAddress = "other_address"

// ReasonJustAnswered is a conflict because somebody else's answer was first.
const ReasonJustAnswered = "just_answered"

// ReasonStale is a conflict because somebody changed the note since the
// version a save was made from, or chose what notifications show since the
// choice to show more was made. Nothing was stored.
const ReasonStale = "stale"

// ReasonWriting is a conflict because the owner is writing in the note: the
// same save may work in a few minutes.
const ReasonWriting = "writing"

// ReasonOwnerOnly is a forbidden because only the owner may do this.
const ReasonOwnerOnly = "owner_only"

// ReasonNeedsUpdate means the app is too old to show whose
// words an artifact holds. It is also a conflict because a message about a key
// is of a later version than the server reads: there the server is the old one.
const ReasonNeedsUpdate = "needs_update"

// ReasonWait is a rate_limited whose call was not begun, because the account
// made too many changes this minute: the same call works after the wait.
const ReasonWait = "wait"

// Reasons an unavailable is about the server's own database. After the second
// nobody knows whether what was asked was stored.
const (
	ReasonDatabaseAway       = "database_away"
	ReasonDatabaseAwayUnsure = "database_away_unsure"
)

// DatabaseAway reports whether err is the server's own database being away:
// gone, starting, read-only, out of connections or its disk full.
func DatabaseAway(err error) bool {
	return HasReason(err, ReasonDatabaseAway) || HasReason(err, ReasonDatabaseAwayUnsure)
}

// Reasons about letting an agent's program use a key.
const (
	ReasonNotPaired    = "not_paired"    // no helper on this computer that the owner allowed
	ReasonPaired       = "paired"        // the computer has another helper already
	ReasonBlocked      = "blocked"       // the owner blocked requests from this computer
	ReasonBadSignature = "bad_signature" // not signed by the helper it names
	ReasonClosed       = "closed"        // the request is over
	ReasonStartLimit   = "start_limit"   // the key started as many commands as one may
)

// Reasons a company sign-in failed. The browser comes back with one of them in
// its address (/signin?error=…), and the web app has the words.
const (
	ReasonSSORefused       = "sso_refused"        // the provider did not sign the person in
	ReasonSSOFailed        = "sso_failed"         // the provider's answer can't be used
	ReasonSSOAway          = "sso_away"           // the provider can't be reached
	ReasonSSOOff           = "sso_off"            // company sign-in is off here
	ReasonSSOOtherAnswer   = "sso_other_answer"   // the answer is not for this attempt
	ReasonSSOMayNotJoin    = "sso_may_not_join"   // not one of the domains or groups that may join
	ReasonSSONotCompany    = "sso_not_company"    // a Google account of none of the companies that may join
	ReasonSSONoEmail       = "sso_no_email"       // no verified email at the provider
	ReasonSSOAccountExists = "sso_account_exists" // an account with that email is there, not connected
	ReasonSSOSignInAgain   = "sso_sign_in_again"  // connecting needs a recent sign-in: signing in again helps
	ReasonSSOElsewhere     = "sso_elsewhere"      // the company account is another account's here
	ReasonSSOOnly          = "sso_only"           // connecting needs another way in, and only an admin can turn one on
	ReasonSigninUsed       = "signin_used"
	ReasonSigninExpired    = "signin_expired"
	ReasonSigninElsewhere  = "signin_elsewhere" // started in another browser
	ReasonSuspended        = "suspended"
)

// Error is the one error type that crosses package boundaries. Msg is safe to
// show to agents and users. Fix, when set, is the exact correction.
type Error struct {
	Kind Kind
	Msg  string
	Fix  string
	// ArtifactID names an existing artifact a conflict is about, when one
	// does (an upload retry with a different audience, a newer version).
	ArtifactID string
	// Reason names the cause for a program, where Kind alone doesn't tell it
	// apart: one of the Reason constants, or empty.
	Reason string
	// Free are handles that are free, when the one asked for is not.
	Free []string
	// RetryAfter, when set, is how long to wait before trying again (a
	// rate limit, or storage that is briefly busy).
	RetryAfter time.Duration
	// Log, when set, is what the server's log says in place of this error:
	// its text repeats another server's words, or names a person or a file.
	Log string
	Err error // wrapped cause, never shown to callers
}

func (e *Error) Error() string {
	s := e.Msg
	if e.Fix != "" {
		s += " (fix: " + e.Fix + ")"
	}
	if e.Err != nil {
		s += ": " + e.Err.Error()
	}
	return s
}

// ForLog returns a copy of e with what the log says in its place.
func (e *Error) ForLog(format string, args ...any) *Error {
	c := *e
	c.Log = fmt.Sprintf(format, args...)
	return &c
}

// LogText is err for the server's log: its text, with Log where an error in
// it has one.
func LogText(err error) string {
	text := err.Error()
	var visit func(error)
	visit = func(err error) {
		if e, ok := err.(*Error); ok && e.Log != "" { //nolint:errorlint // each error of the tree is looked at by itself
			text = strings.ReplaceAll(text, e.Error(), e.Log)
			return
		}
		switch e := err.(type) { //nolint:errorlint // this walks the tree
		case interface{ Unwrap() error }:
			visit(e.Unwrap())
		case interface{ Unwrap() []error }:
			for _, one := range e.Unwrap() {
				visit(one)
			}
		}
	}
	visit(err)
	return text
}

func (e *Error) Unwrap() error { return e.Err }

// WithFix returns a copy of e with the fix text set.
func (e *Error) WithFix(format string, args ...any) *Error {
	c := *e
	c.Fix = fmt.Sprintf(format, args...)
	return &c
}

// WithReason returns a copy of e with the reason set.
func (e *Error) WithReason(reason string) *Error {
	c := *e
	c.Reason = reason
	return &c
}

// WithArtifact returns a copy of e naming the existing artifact it concerns.
func (e *Error) WithArtifact(id string) *Error {
	c := *e
	c.ArtifactID = id
	return &c
}

func newErr(k Kind, format string, args ...any) *Error {
	return &Error{Kind: k, Msg: fmt.Sprintf(format, args...)}
}

// Invalid returns a KindInvalid error with a formatted message.
func Invalid(format string, args ...any) *Error { return newErr(KindInvalid, format, args...) }

// NotFound returns a KindNotFound error with a formatted message.
func NotFound(format string, args ...any) *Error { return newErr(KindNotFound, format, args...) }

// Conflict returns a KindConflict error with a formatted message.
func Conflict(format string, args ...any) *Error { return newErr(KindConflict, format, args...) }

// Unauthorized returns a KindUnauthorized error with a formatted message.
func Unauthorized(format string, args ...any) *Error {
	return newErr(KindUnauthorized, format, args...)
}

// Forbidden returns a KindForbidden error with a formatted message.
func Forbidden(format string, args ...any) *Error { return newErr(KindForbidden, format, args...) }

// Unavailable returns a KindUnavailable error with a formatted message.
func Unavailable(format string, args ...any) *Error { return newErr(KindUnavailable, format, args...) }

// RateLimited is the one answer to too many tries, from any limit or
// lockout: try again after the given time (at least a second).
func RateLimited(after time.Duration) *Error {
	after = max(after, time.Second)
	return &Error{Kind: KindRateLimited, Msg: "too many attempts", Fix: fmt.Sprintf("try again in %d s", Seconds(after)), RetryAfter: after}
}

// Seconds is d in whole seconds, rounded up, as a Retry-After header says it.
func Seconds(d time.Duration) int {
	return int((d + time.Second - 1) / time.Second)
}

// Internal wraps an unexpected error. The message shown to callers is generic.
func Internal(err error, format string, args ...any) *Error {
	e := newErr(KindInternal, format, args...)
	e.Err = err
	return e
}

// KindOf returns the kind of err, or KindInternal for errors that are not *Error.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return KindInternal
}

// HasReason reports whether err is a kernel error with this reason.
func HasReason(err error, reason string) bool {
	var e *Error
	return errors.As(err, &e) && e.Reason == reason
}

// Is reports whether err is a kernel error of kind k.
func Is(err error, k Kind) bool { return err != nil && KindOf(err) == k }
