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
	Account     kernel.OwnerID
	CodeHash    string
	BindingHash string // the browser that asked; empty for an app
	Data        []byte
	CreatedAt   time.Time
	ExpiresAt   time.Time
	// Tries counts the codes checked against this attempt, the right one
	// included.
	Tries  int
	UsedAt *time.Time
}

// EmailCodeRepo stores email codes. Each change is one conditional
// statement, so the cap on tries and the single use hold however many
// requests arrive at once and across restarts.
type EmailCodeRepo interface {
	CreateEmailCode(ctx context.Context, c *EmailCode) error
	// RetireEmailCodes ends every live attempt for this address and purpose.
	RetireEmailCodes(ctx context.Context, email, purpose string, at time.Time) error
	// TryEmailCode counts one more code checked against a live attempt of
	// this purpose (not used, not expired at now, under maxTries) and
	// returns it as counted; NotFound when there is no such attempt.
	TryEmailCode(ctx context.Context, attemptHash, purpose string, now time.Time, maxTries int) (*EmailCode, error)
	// UseEmailCode ends a live attempt; false if it had already ended.
	UseEmailCode(ctx context.Context, attemptHash string, at time.Time) (bool, error)
	// TakeEmailLink ends the live attempt whose link this is and returns it;
	// NotFound when there is none.
	TakeEmailLink(ctx context.Context, linkHash, purpose string, now time.Time, maxTries int) (*EmailCode, error)
	// DeleteOldEmailCodes deletes attempts that expired at now or ended.
	DeleteOldEmailCodes(ctx context.Context, now time.Time) (int, error)
}
