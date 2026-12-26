package sqlstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
)

// OpenAccess identifies a credential without writing it or its stored hash
// to the comparison file. ID stays in memory for CloseOpen only.
type OpenAccess struct {
	Kind, ID, Stamp string
	CreatedAt       int64
}

type accessRows struct{ kind, read, close string }

// $1 and $2 are supported by both drivers. Each read returns the row id,
// what changes on renewal, and when the row was created.
var accessLists = []accessRows{
	{"sign_ins", `SELECT id,token_hash,created_at FROM signin_devices WHERE ended_at IS NULL`, `UPDATE signin_devices SET ended_at=$1 WHERE id=$2`},
	{"local_devices", `SELECT id,'',created_at FROM trusted_devices WHERE removed_at IS NULL`, `UPDATE trusted_devices SET removed_at=$1 WHERE id=$2`},
	{"local_sessions", `SELECT token_hash,'',created_at FROM web_sessions`, `DELETE FROM web_sessions WHERE token_hash=$1`},
	{"machines", `SELECT id,key_hash,created_at FROM machines WHERE removed_at IS NULL`, `UPDATE machines SET removed_at=$1 WHERE id=$2`},
	{"agent_sessions", `SELECT id,key_hash,created_at FROM agent_sessions WHERE revoked_at IS NULL`, `UPDATE agent_sessions SET revoked_at=$1 WHERE id=$2`},
	{"passkeys", `SELECT id,public_key,created_at FROM passkeys`, `DELETE FROM passkeys WHERE id=$1`},
	{"recovery_codes", `SELECT code_hash,'',created_at FROM recovery_codes WHERE used_at IS NULL`, `UPDATE recovery_codes SET used_at=$1 WHERE code_hash=$2`},
	{"owner_password", `SELECT id,password_hash,created_at FROM owners WHERE password_hash<>''`, `UPDATE owners SET password_hash='' WHERE id=$1`},
	{"refresh_tokens", `SELECT token_hash,'',created_at FROM refresh_tokens WHERE used_at IS NULL`, `UPDATE refresh_tokens SET used_at=$1 WHERE token_hash=$2`},
	{"host_keys", `SELECT id,key_hash,created_at FROM host_keys`, `DELETE FROM host_keys WHERE id=$1`},
}

func readAccess(ctx context.Context, q Querier, out *OpenThings) error {
	for _, list := range accessLists {
		err := eachRow(ctx, q, list.read, nil, func(rows *sql.Rows) error {
			a := OpenAccess{Kind: list.kind}
			var value string
			if err := rows.Scan(&a.ID, &value, &a.CreatedAt); err != nil {
				return err
			}
			sum := sha256.Sum256([]byte(a.Kind + "\x00" + a.ID + "\x00" + value))
			a.Stamp = hex.EncodeToString(sum[:])
			out.Access = append(out.Access, a)
			return nil
		})
		if err != nil {
			return err
		}
	}
	return eachRow(ctx, q, `SELECT value FROM settings WHERE key='password_closed_for'`, nil, func(rows *sql.Rows) error {
		return rows.Scan(&out.PasswordClosedFor)
	})
}

func closeAccess(a OpenAccess, now int64, run func(string, ...any) error) error {
	for _, list := range accessLists {
		if list.kind == a.Kind {
			switch a.Kind {
			case "local_sessions", "passkeys", "owner_password", "host_keys":
				return run(list.close, a.ID)
			}
			return run(list.close, now, a.ID)
		}
	}
	return nil
}
