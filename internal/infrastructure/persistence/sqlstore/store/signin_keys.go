package store

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

var b64 = base64.RawURLEncoding

func toPasskey(p db.Passkey) (*access.Passkey, error) {
	id, err1 := b64.DecodeString(p.ID)
	key, err2 := b64.DecodeString(p.PublicKey)
	aaguid, err3 := hex.DecodeString(p.Aaguid)
	if err1 != nil || err2 != nil || err3 != nil {
		return nil, kernel.Internal(nil, "passkey %s is stored wrongly", p.ID)
	}
	// Version the transport list, leaving credentials from earlier servers readable.
	raw, verified := strings.CutPrefix(p.Transports, "uv:")
	var transports []string
	if raw != "" {
		transports = strings.Split(raw, ",")
	}
	return &access.Passkey{ID: id, Account: kernel.OwnerID(p.OwnerID), Name: p.Name, PublicKey: key, SignCount: uint32(p.SignCount), //nolint:gosec // stored from a uint32
		AAGUID: aaguid, Transports: transports, RequireVerification: verified, BackupEligible: p.BackupEligible, BackupState: p.BackupState,
		CreatedAt: tm(p.CreatedAt), LastUsedAt: tm(p.LastUsedAt)}, nil
}

func (r *repo) CreatePasskey(ctx context.Context, p *access.Passkey) error {
	transports := strings.Join(p.Transports, ",")
	if p.RequireVerification {
		transports = "uv:" + transports
	}
	return wrap(r.q.CreatePasskey(ctx, db.CreatePasskeyParams{ID: b64.EncodeToString(p.ID), OwnerID: string(p.Account), Name: p.Name,
		PublicKey: b64.EncodeToString(p.PublicKey), SignCount: int64(p.SignCount), Aaguid: hex.EncodeToString(p.AAGUID),
		Transports: transports, BackupEligible: p.BackupEligible, BackupState: p.BackupState,
		CreatedAt: ms(p.CreatedAt), LastUsedAt: ms(p.LastUsedAt)}), "create passkey")
}

func (r *repo) GetPasskey(ctx context.Context, id []byte) (*access.Passkey, error) {
	p, err := r.q.GetPasskey(ctx, b64.EncodeToString(id))
	if err := notFound(err, "passkey"); err != nil {
		return nil, err
	}
	return toPasskey(p)
}

func (r *repo) ListPasskeys(ctx context.Context, account kernel.OwnerID) ([]access.Passkey, error) {
	rows, err := r.q.ListPasskeys(ctx, string(account))
	if err != nil {
		return nil, wrap(err, "list passkeys")
	}
	out := make([]access.Passkey, 0, len(rows))
	for _, row := range rows {
		p, err := toPasskey(row)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, nil
}

func (r *repo) UsePasskey(ctx context.Context, p *access.Passkey) error {
	return wrap(r.q.UsePasskey(ctx, db.UsePasskeyParams{ID: b64.EncodeToString(p.ID), SignCount: int64(p.SignCount),
		BackupState: p.BackupState, LastUsedAt: ms(p.LastUsedAt)}), "use passkey")
}

func (r *repo) DeletePasskey(ctx context.Context, account kernel.OwnerID, id []byte) (bool, error) {
	n, err := r.q.DeletePasskey(ctx, db.DeletePasskeyParams{OwnerID: string(account), ID: b64.EncodeToString(id)})
	return n > 0, wrap(err, "delete passkey")
}

func (r *repo) ReplaceRecoveryCodes(ctx context.Context, account kernel.OwnerID, hashes []string, at time.Time) error {
	if err := r.q.DeleteRecoveryCodes(ctx, string(account)); err != nil {
		return wrap(err, "drop recovery codes")
	}
	for _, h := range hashes {
		if err := r.q.CreateRecoveryCode(ctx, db.CreateRecoveryCodeParams{CodeHash: h, OwnerID: string(account), CreatedAt: ms(at)}); err != nil {
			return wrap(err, "store recovery code")
		}
	}
	return nil
}

func (r *repo) UseRecoveryCode(ctx context.Context, hash string, at time.Time) (kernel.OwnerID, error) {
	owner, err := r.q.UseRecoveryCode(ctx, db.UseRecoveryCodeParams{CodeHash: hash, UsedAt: nullMS(&at)})
	r.returned(err, 1)
	if err := notFound(r.ended(err), "recovery code"); err != nil {
		return "", err
	}
	return kernel.OwnerID(owner), nil
}

func (r *repo) CreateStep(ctx context.Context, s *access.Step) error {
	return wrap(r.q.CreateSigninStep(ctx, db.CreateSigninStepParams{IDHash: s.IDHash, Kind: s.Kind, OwnerID: string(s.Account),
		BindingHash: s.BindingHash, Data: r.vault.Seal("signin_steps:"+s.IDHash, string(s.Data)), CreatedAt: ms(s.CreatedAt), ExpiresAt: ms(s.ExpiresAt)}), "create sign-in step")
}

func (r *repo) TakeStep(ctx context.Context, kind, idHash string) (*access.Step, error) {
	s, err := r.q.TakeSigninStep(ctx, db.TakeSigninStepParams{IDHash: idHash, Kind: kind})
	r.returned(err, 1)
	if err := notFound(r.ended(err), "sign-in step"); err != nil {
		return nil, err
	}
	s.Data, err = r.vault.Open("signin_steps:"+s.IDHash, s.Data)
	if err != nil {
		return nil, err
	}
	return &access.Step{IDHash: s.IDHash, Kind: s.Kind, Account: kernel.OwnerID(s.OwnerID), BindingHash: s.BindingHash,
		Data: []byte(s.Data), CreatedAt: tm(s.CreatedAt), ExpiresAt: tm(s.ExpiresAt)}, nil
}

func (r *repo) DeleteSteps(ctx context.Context, kind string) error {
	return wrap(r.q.DeleteSigninSteps(ctx, kind), "delete sign-in steps")
}

func (r *repo) DeleteExpiredSteps(ctx context.Context, now time.Time) (int, error) {
	n, err := r.q.DeleteExpiredSigninSteps(ctx, ms(now))
	return int(n), wrap(err, "delete expired sign-in steps")
}

func (r *repo) SSOAccount(ctx context.Context, issuer, subject string) (kernel.OwnerID, error) {
	id, err := r.q.GetSSOIdentity(ctx, db.GetSSOIdentityParams{Issuer: issuer, Subject: subject})
	if err := notFound(err, "SSO identity"); err != nil {
		return "", err
	}
	return kernel.OwnerID(id), nil
}

func (r *repo) SSOIssuers(ctx context.Context, account kernel.OwnerID) ([]string, error) {
	issuers, err := r.q.ListSSOIssuers(ctx, string(account))
	return issuers, wrap(err, "list SSO issuers")
}

func (r *repo) LinkSSO(ctx context.Context, issuer, subject string, account kernel.OwnerID, at time.Time) error {
	return wrap(r.q.CreateSSOIdentity(ctx, db.CreateSSOIdentityParams{Issuer: issuer, Subject: subject, OwnerID: string(account),
		CreatedAt: ms(at)}), "link SSO identity")
}

func (r *repo) AppendSecurity(ctx context.Context, e *access.SecurityEntry) error {
	return wrap(r.q.AppendSecurityLog(ctx, db.AppendSecurityLogParams{ID: e.ID, OwnerID: string(e.Account), At: ms(e.At), Kind: e.Kind,
		Method: e.Method, Device: e.Device, Location: e.Where, Detail: e.Detail}), "append security log")
}

func (r *repo) SecurityLog(ctx context.Context, account kernel.OwnerID, limit int) ([]access.SecurityEntry, error) {
	rows, err := r.q.ListSecurityLog(ctx, db.ListSecurityLogParams{OwnerID: string(account), MaxRows: int64(limit)})
	if err != nil {
		return nil, wrap(err, "read security log")
	}
	out := make([]access.SecurityEntry, 0, len(rows))
	for _, e := range rows {
		out = append(out, access.SecurityEntry{ID: e.ID, Account: kernel.OwnerID(e.OwnerID), At: tm(e.At), Kind: e.Kind, Method: e.Method,
			Device: e.Device, Where: e.Location, Detail: e.Detail})
	}
	return out, nil
}

func (r *repo) SigninSettings(ctx context.Context) ([]byte, error) {
	raw, err := r.q.GetSigninSettings(ctx)
	if err := notFound(err, "sign-in settings"); err != nil {
		return nil, err
	}
	raw, err = r.vault.Open("signin_settings:1", raw)
	return []byte(raw), err
}

func (r *repo) SaveSigninSettings(ctx context.Context, data []byte, at time.Time) error {
	return wrap(r.q.SaveSigninSettings(ctx, db.SaveSigninSettingsParams{Data: r.vault.Seal("signin_settings:1", string(data)), UpdatedAt: ms(at)}), "save sign-in settings")
}

func (r *repo) PasskeySettings(ctx context.Context, account kernel.OwnerID) (access.PasskeySettings, error) {
	rows, err := r.q.PasskeySettings(ctx, string(account))
	if err != nil {
		return access.PasskeySettings{}, wrap(err, "read passkey settings")
	}
	out := access.PasskeySettings{Passkeys: make([]access.Passkey, 0, len(rows))}
	if len(rows) > 0 && rows[0].Server.Valid {
		raw, err := r.vault.Open("signin_settings:1", rows[0].Server.String)
		if err != nil {
			return access.PasskeySettings{}, err
		}
		out.Server = []byte(raw)
	}
	for _, row := range rows {
		out.OldCodes = row.Remaining > 0
		if !row.ID.Valid { // The reminder alone, with no passkeys.
			continue
		}
		pk, err := toPasskey(db.Passkey{
			ID: row.ID.String, OwnerID: row.OwnerID.String, Name: row.Name.String,
			PublicKey: row.PublicKey.String, SignCount: row.SignCount.Int64, Aaguid: row.Aaguid.String,
			Transports: row.Transports.String, BackupEligible: row.BackupEligible.Bool, BackupState: row.BackupState.Bool,
			CreatedAt: row.CreatedAt.Int64, LastUsedAt: row.LastUsedAt.Int64,
		})
		if err != nil {
			return access.PasskeySettings{}, err
		}
		out.Passkeys = append(out.Passkeys, *pk)
	}
	return out, nil
}
