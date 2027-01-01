package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func toEmailCode(c db.EmailCode) *access.EmailCode {
	return &access.EmailCode{AttemptHash: c.AttemptHash, LinkHash: c.LinkHash, Purpose: c.Purpose, Email: c.Email,
		Account: kernel.OwnerID(c.OwnerID), CodeHash: c.CodeHash, BindingHash: c.BindingHash, Data: []byte(c.Data),
		CreatedAt: tm(c.CreatedAt), ExpiresAt: tm(c.ExpiresAt), Tries: int(c.Tries), UsedAt: nullTime(c.UsedAt)}
}

func (r *repo) CreateEmailCode(ctx context.Context, c *access.EmailCode) error {
	err := r.q.CreateEmailCode(ctx, db.CreateEmailCodeParams{AttemptHash: c.AttemptHash, LinkHash: c.LinkHash, Purpose: c.Purpose,
		Email: c.Email, OwnerID: string(c.Account), CodeHash: c.CodeHash, BindingHash: c.BindingHash, Data: string(c.Data),
		CreatedAt: ms(c.CreatedAt), ExpiresAt: ms(c.ExpiresAt)})
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("another code for this address is being sent").WithFix("try again")
	}
	return wrap(err, "create email code")
}

func (r *repo) RetireEmailCodes(ctx context.Context, c *access.EmailCode, since, at time.Time) error {
	return wrap(r.q.RetireEmailCodes(ctx, db.RetireEmailCodesParams{UsedAt: nullMS(&at), Email: c.Email, Purpose: c.Purpose,
		BindingHash: c.BindingHash, Data: string(c.Data), Since: ms(since)}), "retire email codes")
}

func (r *repo) EmailCodeAsked(ctx context.Context, c *access.EmailCode, since time.Time) (bool, error) {
	n, err := r.q.CountEmailCodesAsked(ctx, db.CountEmailCodesAskedParams{Email: c.Email, Purpose: c.Purpose, BindingHash: c.BindingHash,
		Data: string(c.Data), Since: ms(since)})
	return n > 0, wrap(err, "email code asked for")
}

func (r *repo) EmailCodeLive(ctx context.Context, attemptHash string) (bool, error) {
	n, err := r.q.CountLiveEmailCodes(ctx, attemptHash)
	return n > 0, wrap(err, "email code still live")
}

func (r *repo) TryEmailCode(ctx context.Context, attemptHash, purpose string, now time.Time, maxTries int) (*access.EmailCode, error) {
	c, err := r.q.TryEmailCode(ctx, db.TryEmailCodeParams{AttemptHash: attemptHash, Purpose: purpose, Now: ms(now), MaxTries: int64(maxTries)})
	r.returned(err, 1)
	if err := notFound(r.ended(err), "email code"); err != nil {
		return nil, err
	}
	return toEmailCode(c), nil
}

func (r *repo) UseEmailCode(ctx context.Context, attemptHash string, at time.Time) (bool, error) {
	n, err := r.q.UseEmailCode(ctx, db.UseEmailCodeParams{UsedAt: nullMS(&at), AttemptHash: attemptHash})
	return n == 1, wrap(err, "use email code")
}

func (r *repo) TakeEmailLink(ctx context.Context, linkHash, purpose, bindingHash string, now time.Time, maxTries int) (*access.EmailCode, error) {
	c, err := r.q.TakeEmailLink(ctx, db.TakeEmailLinkParams{UsedAt: nullMS(&now), LinkHash: linkHash, Purpose: purpose,
		BindingHash: bindingHash, Now: ms(now), MaxTries: int64(maxTries)})
	r.returned(err, 1)
	if err := notFound(r.ended(err), "email link"); err != nil {
		return nil, err
	}
	return toEmailCode(c), nil
}

func (r *repo) EndAccountEmailCodes(ctx context.Context, account kernel.OwnerID, at time.Time) error {
	return wrap(r.q.EndAccountEmailCodes(ctx, db.EndAccountEmailCodesParams{UsedAt: nullMS(&at), OwnerID: string(account)}), "end an account's email codes")
}

func (r *repo) DeleteOldEmailCodes(ctx context.Context, now time.Time) (int, error) {
	n, err := r.q.DeleteOldEmailCodes(ctx, ms(now))
	return int(n), wrap(err, "delete old email codes")
}

// ensureGuard makes the address's guard row, so the counting UPDATE that
// follows is one atomic statement whether or not the row was there.
func (r *repo) ensureGuard(ctx context.Context, email, purpose string) error {
	return wrap(r.q.EnsureEmailCodeGuard(ctx, db.EnsureEmailCodeGuardParams{Email: email, Purpose: purpose}), "make email code guard")
}

func (r *repo) CountEmailSent(ctx context.Context, email, purpose string, now, windowStart time.Time) (int, time.Time, error) {
	if err := r.ensureGuard(ctx, email, purpose); err != nil {
		return 0, time.Time{}, err
	}
	row, err := r.q.CountEmailSent(ctx, db.CountEmailSentParams{Email: email, Purpose: purpose, Now: ms(now), WindowStart: ms(windowStart)})
	r.returned(err, 1)
	return int(row.Sent), tm(row.SentSince), wrap(r.ended(err), "count emails sent")
}

func (r *repo) EmailCodeLockedUntil(ctx context.Context, email, purpose string) (time.Time, error) {
	until, err := r.q.EmailCodeLockedUntil(ctx, db.EmailCodeLockedUntilParams{Email: email, Purpose: purpose})
	if errors.Is(err, sql.ErrNoRows) || (err == nil && until == 0) {
		return time.Time{}, nil
	}
	return tm(until), wrap(err, "read email code lockout")
}

func (r *repo) CountEmailCodeFailure(ctx context.Context, email, purpose string, now, since, quietSince time.Time) (int, int, error) {
	if err := r.ensureGuard(ctx, email, purpose); err != nil {
		return 0, 0, err
	}
	row, err := r.q.CountEmailCodeFailure(ctx, db.CountEmailCodeFailureParams{Email: email, Purpose: purpose, Now: ms(now), FailuresStart: ms(since), QuietStart: ms(quietSince)})
	r.returned(err, 1)
	return int(row.Failures), int(row.Lockouts), wrap(r.ended(err), "count wrong email codes")
}

func (r *repo) LockEmailCodes(ctx context.Context, email, purpose string, until time.Time) error {
	return wrap(r.q.LockEmailCodes(ctx, db.LockEmailCodesParams{LockedUntil: ms(until), Email: email, Purpose: purpose}), "lock email codes")
}

func (r *repo) ClearEmailCodeFailures(ctx context.Context, email, purpose string) error {
	return wrap(r.q.ClearEmailCodeFailures(ctx, db.ClearEmailCodeFailuresParams{Email: email, Purpose: purpose}), "clear wrong email codes")
}

func (r *repo) DeleteQuietEmailCodeGuards(ctx context.Context, now, windowStart, failuresStart, quietStart time.Time) (int, error) {
	n, err := r.q.DeleteQuietEmailCodeGuards(ctx, db.DeleteQuietEmailCodeGuardsParams{WindowStart: ms(windowStart),
		FailuresStart: ms(failuresStart), Now: ms(now), QuietStart: ms(quietStart)})
	return int(n), wrap(err, "delete quiet email code guards")
}

func (r *repo) DeleteUnownedSecurityLog(ctx context.Context) (int, error) {
	n, err := r.q.DeleteUnownedSecurityLog(ctx)
	return int(n), wrap(err, "delete unowned security log")
}
