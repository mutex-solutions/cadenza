package sqlstore

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"strings"
)

// CodeTag keeps the unique live-code index and the by-code lookup. The code column
// holds a keyed lookup tag. The request proof column holds both original
// values, sealed for that row. Neither is needed outside the access repo.
func (v *Vault) CodeTag(table, code string) string {
	if v == nil {
		return code
	}
	m := hmac.New(sha256.New, v.lookup)
	m.Write([]byte("code:" + table + ":" + code))
	return hex.EncodeToString(m.Sum(nil))
}

// SealCode prepares the lookup and proof columns together.
func (v *Vault) SealCode(table, id, code, hash string) (string, string) {
	if v == nil {
		return code, hash
	}
	return v.CodeTag(table, code), v.Seal(table+":"+id, code+"\x00"+hash)
}

// OpenCode verifies both the row and its lookup tag.
func (v *Vault) OpenCode(table, id, tag, value string) (string, string, error) {
	if v == nil {
		return tag, value, nil
	}
	plain, err := v.Open(table+":"+id, value)
	code, hash, ok := strings.Cut(plain, "\x00")
	if err != nil || !ok || v.CodeTag(table, code) != tag {
		return "", "", errWrongKey
	}
	return code, hash, nil
}

func rewrapCodes(ctx context.Context, tx *sql.Tx, table string, old, next *Vault) error {
	type row struct{ id, tag, value string }
	var changed []row
	query := `SELECT id,code,secret_hash FROM ` + table
	err := eachRow(ctx, tx, query, nil, func(rows *sql.Rows) error {
		var r row
		if err := rows.Scan(&r.id, &r.tag, &r.value); err != nil {
			return err
		}
		code, hash := r.tag, r.value
		if strings.HasPrefix(hash, "v1.") {
			if old == nil || next == nil {
				return errWrongKey
			}
			var err error
			code, hash, err = old.OpenCode(table, r.id, r.tag, r.value)
			if err != nil {
				return err
			}
			if old.fingerprint == next.fingerprint {
				return nil
			}
		}
		if next != nil {
			r.tag, r.value = next.SealCode(table, r.id, code, hash)
			changed = append(changed, r)
		}
		return nil
	})
	if err != nil {
		return err
	}
	update := "UPDATE " + table + " SET code=$1,secret_hash=$2 WHERE id=$3" //nolint:gosec // only the two request tables
	for _, r := range changed {
		if _, err := tx.ExecContext(ctx, update, r.tag, r.value, r.id); err != nil {
			return err
		}
	}
	return nil
}
