package sqlstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"strings"
)

// OpenAccess identifies a credential without writing it or its stored hash
// to the comparison file. ID stays in memory for CloseOpen only.
type OpenAccess struct {
	Kind, ID, Stamp string
	CreatedAt       int64
}

type accessRows struct {
	kind, read, close string
	table             string // set where a database can be from before it
}

// $1 and $2 are supported by both drivers. Each read returns the row id,
// what changes on renewal, and when the row was created. close gets the time
// as $1 and the id as $2, or only the id.
var accessLists = []accessRows{
	{kind: "sign_ins", read: `SELECT id,token_hash,created_at FROM signin_devices WHERE ended_at IS NULL`, close: `UPDATE signin_devices SET ended_at=$1 WHERE id=$2`},
	{kind: "local_devices", read: `SELECT id,'',created_at FROM trusted_devices WHERE removed_at IS NULL`, close: `UPDATE trusted_devices SET removed_at=$1 WHERE id=$2`},
	{kind: "local_sessions", read: `SELECT token_hash,'',created_at FROM web_sessions`, close: `DELETE FROM web_sessions WHERE token_hash=$1`},
	{kind: "machines", read: `SELECT id,key_hash,created_at FROM machines WHERE removed_at IS NULL`, close: `UPDATE machines SET removed_at=$1 WHERE id=$2`},
	{kind: "agent_sessions", read: `SELECT id,key_hash,created_at FROM agent_sessions WHERE revoked_at IS NULL`, close: `UPDATE agent_sessions SET revoked_at=$1 WHERE id=$2`},
	{kind: "passkeys", read: `SELECT id,public_key,created_at FROM passkeys`, close: `DELETE FROM passkeys WHERE id=$1`},
	{kind: "recovery_codes", read: `SELECT code_hash,'',created_at FROM recovery_codes WHERE used_at IS NULL`, close: `UPDATE recovery_codes SET used_at=$1 WHERE code_hash=$2`},
	{kind: "owner_password", read: `SELECT id,password_hash,created_at FROM owners WHERE password_hash<>''`, close: `UPDATE owners SET password_hash='' WHERE id=$1`},
	{kind: "refresh_tokens", read: `SELECT token_hash,'',created_at FROM refresh_tokens WHERE used_at IS NULL`, close: `UPDATE refresh_tokens SET used_at=$1 WHERE token_hash=$2`},
	{kind: "host_keys", read: `SELECT id,key_hash,created_at FROM host_keys`, close: `DELETE FROM host_keys WHERE id=$1`},
	// What is taken back, used or stopped since is no longer among these. One
	// that ran out counts as open: it ran out in the backup too.
	{kind: "invitations", read: `SELECT id,token_hash,created_at FROM invites WHERE closed_at IS NULL`, close: `UPDATE invites SET closed_at=$1 WHERE id=$2`},
	{kind: "invite_links", table: "invite_links", read: `SELECT id,token_hash,created_at FROM invite_links WHERE ended=0 AND used<people`,
		close: `UPDATE invite_links SET ended=1 WHERE id=$1`},
	// Taking one of these back changes its end, so the end is part of what is
	// compared. One that ends as it was made is only a stop link, and no invitation.
	{kind: "share_invitations", read: `SELECT id,token_hash || ':' || CAST(expires_at AS TEXT),created_at FROM share_invites
		WHERE claimed_at IS NULL AND expires_at>created_at+1`, close: `UPDATE share_invites SET expires_at=created_at+1 WHERE id=$1`},
}

// AccessKinds are the kinds of OpenAccess this version reads and closes.
func AccessKinds() []string {
	kinds := make([]string, 0, len(accessLists))
	for _, list := range accessLists {
		kinds = append(kinds, list.kind)
	}
	return kinds
}

func readAccess(ctx context.Context, q Querier, d Dialect, out *OpenThings) error {
	for _, list := range accessLists {
		if list.table != "" {
			if there, err := hasTable(ctx, q, d, list.table); err != nil {
				return err
			} else if !there {
				continue
			}
		}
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
			if strings.Contains(list.close, "$2") {
				return run(list.close, now, a.ID)
			}
			return run(list.close, a.ID)
		}
	}
	return nil
}
