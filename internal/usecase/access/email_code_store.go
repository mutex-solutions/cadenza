package access

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// EmailCode is one request for an emailed code and link: an attempt. The
// client that asked holds the attempt id; only its hash is stored, and the
// code is stored as an HMAC keyed by that id (emailCodeHash), so the table
// alone does not give the codes away. UsedAt ends the attempt for the code
// and the link alike.
type EmailCode struct {
	AttemptHash string
	LinkHash    string
	Purpose     string
	Email       string
	// Account is the account the address belongs to; empty when there is
	// none (an unknown address, first-run setup, an invite).
	Account  kernel.OwnerID
	CodeHash string
	// BindingHash is the client that asked: a browser's sign-in cookie or
	// the phone app's own key (bindingHash, appBindingHash).
	BindingHash string
	Data        []byte
	CreatedAt   time.Time
	ExpiresAt   time.Time
	// Tries counts the codes checked against this attempt, the right one
	// included.
	Tries  int
	UsedAt *time.Time
}

// EmailCodeRepo stores email codes and their per-address guards. Each
// change is one conditional statement, so the caps on tries and emails and
// the single use hold however many requests arrive at once, and across
// restarts.
type EmailCodeRepo interface {
	// CreateEmailCode stores a live attempt; Conflict while the same client
	// has another live attempt for this address and purpose.
	CreateEmailCode(ctx context.Context, c *EmailCode) error
	// RetireEmailCodes ends the live attempt of c's client for this address
	// and purpose, unless EmailCodeAsked(c, since) would find it: one stored
	// after that looked stays, and CreateEmailCode refuses c beside it. Other
	// clients' attempts stay.
	RetireEmailCodes(ctx context.Context, c *EmailCode, since, at time.Time) error
	// EmailCodeAsked reports whether c's client has a live attempt for the
	// same address, purpose and data that it asked for after since.
	EmailCodeAsked(ctx context.Context, c *EmailCode, since time.Time) (bool, error)
	// EmailCodeLive reports whether an attempt is there and has not ended; it
	// doesn't look at the time.
	EmailCodeLive(ctx context.Context, attemptHash string) (bool, error)
	// TryEmailCode counts one more code checked against a live attempt of
	// this purpose (not used, not expired at now, under maxTries) and
	// returns it as counted; NotFound when there is no such attempt.
	TryEmailCode(ctx context.Context, attemptHash, purpose string, now time.Time, maxTries int) (*EmailCode, error)
	// UseEmailCode ends a live attempt; false if it had already ended.
	UseEmailCode(ctx context.Context, attemptHash string, at time.Time) (bool, error)
	// TakeEmailLink ends the live attempt whose link this is, if the same
	// client asked for it, and returns it; NotFound otherwise, leaving the
	// attempt as it was.
	TakeEmailLink(ctx context.Context, linkHash, purpose, bindingHash string, now time.Time, maxTries int) (*EmailCode, error)
	// EndAccountEmailCodes ends every live attempt of the account, with its
	// code and its link.
	EndAccountEmailCodes(ctx context.Context, account kernel.OwnerID, at time.Time) error
	// DeleteOldEmailCodes deletes attempts that expired at now or ended.
	DeleteOldEmailCodes(ctx context.Context, now time.Time) (int, error)

	// CountEmailSent counts one email to the address and returns how many
	// went out since the window that began after windowStart, and when that
	// window began.
	CountEmailSent(ctx context.Context, email, purpose string, now, windowStart time.Time) (int, time.Time, error)
	// EmailCodeLockedUntil is when the address's code lockout ends; zero
	// when it has none.
	EmailCodeLockedUntil(ctx context.Context, email, purpose string) (time.Time, error)
	// CountEmailCodeFailure counts one wrong code for the address (failures
	// older than since are forgotten, and lockouts after a quiet spell since
	// quietSince) and returns the count and how often the address was locked
	// before.
	CountEmailCodeFailure(ctx context.Context, email, purpose string, now, since, quietSince time.Time) (failures, lockouts int, err error)
	// LockEmailCodes locks the address's codes until then and starts its
	// failure count again.
	LockEmailCodes(ctx context.Context, email, purpose string, until time.Time) error
	// ClearEmailCodeFailures forgets the address's wrong codes and lockouts.
	ClearEmailCodeFailures(ctx context.Context, email, purpose string) error
	// DeleteQuietEmailCodeGuards deletes guards with nothing to remember:
	// no email since windowStart, and no lockout and no wrong code since
	// failuresStart, or a lockout over and no wrong code since quietStart.
	DeleteQuietEmailCodeGuards(ctx context.Context, now, windowStart, failuresStart, quietStart time.Time) (int, error)
	// DeleteUnownedSecurityLog deletes the log lines written for addresses
	// with no account.
	DeleteUnownedSecurityLog(ctx context.Context) (int, error)
}
