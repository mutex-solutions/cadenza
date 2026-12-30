package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// Sign-in reads and makes accounts in the accounts table (package account
// owns the rules; an SSO first sign-in that may join adds one here).
func toSigninAccount(a db.Account) *access.Account {
	return &access.Account{ID: kernel.OwnerID(a.ID), Email: a.Email, PendingEmail: a.PendingEmail, Name: a.Name,
		Role: access.AccountRole(a.Role), RoleFromSSO: a.RoleFromSso, Suspended: a.SuspendedAt.Valid, CreatedAt: tm(a.CreatedAt)}
}

func (r *repo) Account(ctx context.Context, id kernel.OwnerID) (*access.Account, error) {
	o, err := r.q.GetAccount(ctx, string(id))
	if err := notFound(err, "account"); err != nil {
		return nil, err
	}
	return toSigninAccount(o), nil
}

func (r *repo) AccountByEmail(ctx context.Context, email string) (*access.Account, error) {
	o, err := r.q.GetAccountByEmail(ctx, email)
	if err := notFound(err, "account"); err != nil {
		return nil, err
	}
	return toSigninAccount(o), nil
}

func (r *repo) CreateSigninAccount(ctx context.Context, a *access.Account) error {
	err := r.q.CreateAccount(ctx, db.CreateAccountParams{ID: string(a.ID), CreatedAt: ms(a.CreatedAt), Email: a.Email,
		PendingEmail: a.PendingEmail, Name: a.Name, Role: string(a.Role), RoleFromSso: a.RoleFromSSO})
	if sqlstore.IsUniqueViolation(err) {
		return kernel.Conflict("an account with this email exists already")
	}
	return wrap(err, "create account")
}

func (r *repo) SetSigninRole(ctx context.Context, id kernel.OwnerID, role access.AccountRole, fromSSO bool) error {
	n, err := r.q.SetAccountRole(ctx, db.SetAccountRoleParams{ID: string(id), Role: string(role), RoleFromSso: fromSSO})
	return oneRow(n, err, "account", "set role")
}

func (r *repo) SetPendingAccountEmail(ctx context.Context, id kernel.OwnerID, email string) error {
	n, err := r.q.SetPendingAccountEmail(ctx, db.SetPendingAccountEmailParams{ID: string(id), Email: email})
	return oneRow(n, err, "account", "set pending email")
}

func (r *repo) VerifyAccountEmail(ctx context.Context, id kernel.OwnerID, email string) (bool, error) {
	n, err := r.q.VerifyAccountEmail(ctx, db.VerifyAccountEmailParams{ID: string(id), Email: email})
	if sqlstore.IsUniqueViolation(err) {
		return false, kernel.Conflict("another account uses this email").WithFix("use another address")
	}
	return n > 0, wrap(err, "verify account email")
}

// oneRow is the error of a change that must touch one row: NotFound if none.
func oneRow(n int64, err error, what, doing string) error {
	if err != nil {
		return wrap(err, doing)
	}
	if n == 0 {
		return kernel.NotFound("%s not found", what)
	}
	return nil
}

func toSigninDevice(d db.SigninDevice) *accessdomain.Device {
	return &accessdomain.Device{ID: d.ID, Account: kernel.OwnerID(d.OwnerID), Kind: d.Kind, Name: d.Name, Where: d.Location, Method: d.Method,
		TokenHash: d.TokenHash, TokenExpiresAt: tm(d.TokenExpiresAt), CreatedAt: tm(d.CreatedAt), LastUsedAt: tm(d.LastUsedAt),
		ExpiresAt: tm(d.ExpiresAt), Idle: time.Duration(d.IdleMs) * time.Millisecond, EndedAt: nullTime(d.EndedAt), Parent: d.ParentID,
		ApprovedBy: d.ApprovedBy}
}

func (r *repo) CreateSigninDevice(ctx context.Context, d *accessdomain.Device) error {
	return wrap(r.q.SigninCreateDevice(ctx, db.SigninCreateDeviceParams{ID: d.ID, OwnerID: string(d.Account), Kind: d.Kind, Name: d.Name,
		Location: d.Where, Method: d.Method, TokenHash: d.TokenHash, TokenExpiresAt: ms(d.TokenExpiresAt), CreatedAt: ms(d.CreatedAt),
		LastUsedAt: ms(d.LastUsedAt), ExpiresAt: ms(d.ExpiresAt), IdleMs: d.Idle.Milliseconds(), ParentID: d.Parent,
		ApprovedBy: d.ApprovedBy}), "create device")
}

func (r *repo) GetSigninDevice(ctx context.Context, id string) (*accessdomain.Device, error) {
	d, err := r.q.SigninGetDevice(ctx, id)
	if err := notFound(err, "signed-in device"); err != nil {
		return nil, err
	}
	return toSigninDevice(d), nil
}

func (r *repo) GetSigninDeviceByToken(ctx context.Context, tokenHash string) (*accessdomain.Device, error) {
	d, err := r.q.SigninGetDeviceByToken(ctx, tokenHash)
	if err := notFound(err, "signed-in device"); err != nil {
		return nil, err
	}
	return toSigninDevice(d), nil
}

func (r *repo) TouchSigninDevice(ctx context.Context, id string, at time.Time) error {
	return wrap(r.q.SigninTouchDevice(ctx, db.SigninTouchDeviceParams{ID: id, LastUsedAt: ms(at)}), "touch device")
}

func (r *repo) RenewSigninDevice(ctx context.Context, rn access.DeviceRenewal) (bool, error) {
	n, err := r.q.SigninRenewDevice(ctx, db.SigninRenewDeviceParams{ID: rn.ID, TokenHash: rn.TokenHash, TokenExpiresAt: ms(rn.TokenExpiresAt),
		ExpiresAt: ms(rn.ExpiresAt), LastUsedAt: ms(rn.At)})
	return n > 0, wrap(err, "renew device")
}

func (r *repo) EndSigninDevice(ctx context.Context, account kernel.OwnerID, id string, at time.Time) (bool, error) {
	n, err := r.q.SigninEndDevice(ctx, db.SigninEndDeviceParams{OwnerID: string(account), ID: id, EndedAt: nullMS(&at)})
	if err != nil || n == 0 {
		return false, wrap(err, "end device")
	}
	return true, r.signInsEnded(ctx, account, at, []string{id})
}

func (r *repo) ClearSigninDeviceParent(ctx context.Context, account kernel.OwnerID, id string) error {
	_, err := r.q.SigninClearDeviceParent(ctx, db.SigninClearDeviceParentParams{OwnerID: string(account), ID: id})
	return wrap(err, "clear device parent")
}

func (r *repo) EndOtherSigninDevices(ctx context.Context, account kernel.OwnerID, keep string, at time.Time) (int, error) {
	ids, err := r.q.SigninEndOtherDevices(ctx, db.SigninEndOtherDevicesParams{OwnerID: string(account), Keep: keep, EndedAt: nullMS(&at)})
	r.returned(err, len(ids))
	if err := r.ended(err); err != nil {
		return 0, wrap(err, "end other devices")
	}
	return len(ids), r.signInsEnded(ctx, account, at, ids)
}

func (r *repo) ListSigninDevices(ctx context.Context, account kernel.OwnerID, now time.Time) ([]accessdomain.Device, error) {
	rows, err := r.q.SigninListDevices(ctx, db.SigninListDevicesParams{OwnerID: string(account), Now: ms(now)})
	if err != nil {
		return nil, wrap(err, "list devices")
	}
	out := make([]accessdomain.Device, 0, len(rows))
	for _, d := range rows {
		out = append(out, *toSigninDevice(d))
	}
	return out, nil
}

func (r *repo) CreateRefreshToken(ctx context.Context, t *access.RefreshToken) error {
	return wrap(r.q.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{TokenHash: t.TokenHash, DeviceID: t.DeviceID, OwnerID: string(t.Account),
		CreatedAt: ms(t.CreatedAt), ExpiresAt: ms(t.ExpiresAt)}), "create refresh token")
}

func (r *repo) GetRefreshToken(ctx context.Context, tokenHash string) (*access.RefreshToken, error) {
	t, err := r.q.GetRefreshToken(ctx, tokenHash)
	if err := notFound(err, "refresh token"); err != nil {
		return nil, err
	}
	return &access.RefreshToken{TokenHash: t.TokenHash, DeviceID: t.DeviceID, Account: kernel.OwnerID(t.OwnerID), CreatedAt: tm(t.CreatedAt),
		ExpiresAt: tm(t.ExpiresAt), UsedAt: nullTime(t.UsedAt)}, nil
}

func (r *repo) UseRefreshToken(ctx context.Context, tokenHash string, at time.Time) (bool, error) {
	n, err := r.q.UseRefreshToken(ctx, db.UseRefreshTokenParams{TokenHash: tokenHash, UsedAt: nullMS(&at)})
	return n > 0, wrap(err, "use refresh token")
}
