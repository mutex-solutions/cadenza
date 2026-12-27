package sqlstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/sealed"
)

// Fingerprint is a short identifier for matching a backup to a key.
func Fingerprint(key []byte) string {
	if len(key) == 0 {
		return ""
	}
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:16])
}

// Vault is nil on installations without a wrapping key.
type Vault struct {
	box         *sealed.Box
	fingerprint string
	lookup      []byte
}

// NewVault accepts a wrapping key or no key for unwrapped storage.
func NewVault(key []byte) (*Vault, error) {
	if len(key) == 0 {
		return nil, nil
	}
	b, err := sealed.New(key)
	if err != nil {
		return nil, err
	}
	lookup := sha256.Sum256(append([]byte("Cadenza connection codes\x00"), key...))
	return &Vault{b, Fingerprint(key), lookup[:]}, nil
}

// Seal binds a stored secret to its column and row.
func (v *Vault) Seal(use, value string) string {
	if v == nil {
		return value
	}
	return v.box.Seal(value, use)
}

// Open returns the original value only in the same context.
func (v *Vault) Open(use, value string) (string, error) {
	if v == nil {
		return value, nil
	}
	return v.box.Open(value, use)
}

// SecretSetting excludes public settings and per-account preferences.
func SecretSetting(name string) bool {
	switch name {
	case "address_key", "file_signing_seed", "blob_signing_secret", "vapid_private", "relay_key", HandleSecret:
		return true
	}
	return false
}

var errWrongKey = errors.New("cannot open the server's secrets; supply the original CADENZA_SECRET_KEY or CADENZA_SECRET_KEY_FILE")

type secretColumn struct{ table, id, col, filter string }

var secretColumns = []secretColumn{
	{"settings", "key", "value", ` WHERE key IN ('address_key','file_signing_seed','blob_signing_secret','vapid_private','relay_key','handle_hash_key')`},
	{"signin_settings", "id", "data", ""},
	{"share_hosts", "id", "host_key", ""},
	{"signin_steps", "id_hash", "data", ""},
	{"devices", "id", "token", ""},
}

// Rewrap verifies every existing envelope before committing. The fingerprint
// and values are always from the same transaction, even after a power loss.
func Rewrap(ctx context.Context, tx *sql.Tx, d Dialect, old, next *Vault) error {
	var mark string
	err := tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE key='secret_key_fingerprint'`).Scan(&mark)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if mark != "" && (old == nil || mark != old.fingerprint || next == nil) {
		return errWrongKey
	}
	for _, table := range []string{"pairings", "device_requests"} {
		if err := rewrapCodes(ctx, tx, table, old, next); err != nil {
			return err
		}
	}
	for _, c := range secretColumns {
		if err := c.rewrap(ctx, tx, d, old, next); err != nil {
			return err
		}
	}
	if next != nil && mark != next.fingerprint {
		_, err = tx.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES ('secret_key_fingerprint',$1) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, next.fingerprint)
		return err
	}
	return nil
}

func (c secretColumn) rewrap(ctx context.Context, tx *sql.Tx, d Dialect, old, next *Vault) error {
	// Close the cursor before updating: Postgres uses one connection per transaction.
	changed := map[string]string{}
	query := "SELECT " + c.id + "," + c.col + " FROM " + c.table + c.filter
	err := eachRow(ctx, tx, query, nil, func(rows *sql.Rows) error {
		var id, value string
		if err := rows.Scan(&id, &value); err != nil {
			return err
		}
		use := c.table + ":" + id
		if strings.HasPrefix(value, "v1.") {
			if old == nil || next == nil {
				return errWrongKey
			}
			plain, err := old.Open(use, value)
			if err != nil {
				return errWrongKey
			}
			if old.fingerprint == next.fingerprint {
				return nil
			}
			value = plain
		}
		if next != nil {
			changed[id] = next.Seal(use, value)
		}
		return nil
	})
	if err != nil {
		return err
	}
	update := "UPDATE " + c.table + " SET " + c.col + "=" + placeholder(d, 1) + " WHERE " + c.id + "=" + placeholder(d, 2) //nolint:gosec // fixed schema names above
	for id, value := range changed {
		if _, err := tx.ExecContext(ctx, update, value, id); err != nil {
			return err
		}
	}
	return nil
}
