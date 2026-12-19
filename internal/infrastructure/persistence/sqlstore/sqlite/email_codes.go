package sqlite

// This file is the source of postgres/email_codes.go: `make gen` copies it
// with the package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func toEmailCode(c db.EmailCode) *access.EmailCode {
	return &access.EmailCode{AttemptHash: c.AttemptHash, LinkHash: c.LinkHash, Purpose: c.Purpose, Email: c.Email,
		Account: kernel.OwnerID(c.OwnerID), CodeHash: c.CodeHash, BindingHash: c.BindingHash, Data: []byte(c.Data),
		CreatedAt: tm(c.CreatedAt), ExpiresAt: tm(c.ExpiresAt), Tries: int(c.Tries), UsedAt: nullTime(c.UsedAt)}
}

func (r *repo) CreateEmailCode(ctx context.Context, c *access.EmailCode) error {
	return wrap(r.q.CreateEmailCode(ctx, db.CreateEmailCodeParams{AttemptHash: c.AttemptHash, LinkHash: c.LinkHash, Purpose: c.Purpose,
		Email: c.Email, OwnerID: string(c.Account), CodeHash: c.CodeHash, BindingHash: c.BindingHash, Data: string(c.Data),
		CreatedAt: ms(c.CreatedAt), ExpiresAt: ms(c.ExpiresAt)}), "create email code")
}

func (r *repo) RetireEmailCodes(ctx context.Context, email, purpose string, at time.Time) error {
	return wrap(r.q.RetireEmailCodes(ctx, db.RetireEmailCodesParams{UsedAt: nullMS(&at), Email: email, Purpose: purpose}),
		"retire email codes")
}

func (r *repo) TryEmailCode(ctx context.Context, attemptHash, purpose string, now time.Time, maxTries int) (*access.EmailCode, error) {
	c, err := r.q.TryEmailCode(ctx, db.TryEmailCodeParams{AttemptHash: attemptHash, Purpose: purpose, Now: ms(now), MaxTries: int64(maxTries)})
	if err := notFound(err, "email code"); err != nil {
		return nil, err
	}
	return toEmailCode(c), nil
}

func (r *repo) UseEmailCode(ctx context.Context, attemptHash string, at time.Time) (bool, error) {
	n, err := r.q.UseEmailCode(ctx, db.UseEmailCodeParams{UsedAt: nullMS(&at), AttemptHash: attemptHash})
	return n == 1, wrap(err, "use email code")
}

func (r *repo) TakeEmailLink(ctx context.Context, linkHash, purpose string, now time.Time, maxTries int) (*access.EmailCode, error) {
	c, err := r.q.TakeEmailLink(ctx, db.TakeEmailLinkParams{UsedAt: nullMS(&now), LinkHash: linkHash, Purpose: purpose,
		Now: ms(now), MaxTries: int64(maxTries)})
	if err := notFound(err, "email link"); err != nil {
		return nil, err
	}
	return toEmailCode(c), nil
}

func (r *repo) DeleteOldEmailCodes(ctx context.Context, now time.Time) (int, error) {
	n, err := r.q.DeleteOldEmailCodes(ctx, ms(now))
	return int(n), wrap(err, "delete old email codes")
}
