package sqlstore

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// HandleSecret is the setting with the key of HashHandle.
const HandleSecret = "handle_hash_key"

// HashHandle is a handle as share_old_handles keeps it: the same for its
// look-alikes, and not to be read back.
func HashHandle(secret, handle string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(sharingdomain.Skeleton(handle)))
	return hex.EncodeToString(m.Sum(nil))
}

// HandlesLock is the PostgreSQL advisory lock of everyone's handles. No
// account's lock (postgres.LockOwner) shares its class.
const HandlesLock int64 = 0x63616402 << 32

// handleTables hold an account's handles.
var handleTables = []string{"share_old_handles", "share_profiles"}

// deleteHandles deletes the handles of an account about to be deleted, and
// holds them. The lock comes first, so a change on its way is seen, or finds
// the account gone. It comes after the account's other rows, as in every
// transaction (sharing.Repo.LockHandles).
func deleteHandles(ctx context.Context, tx *sql.Tx, d Dialect, del account.Deletion, vault *Vault) error {
	if d == Postgres { // SQLite has one writer at a time
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", HandlesLock); err != nil {
			return kernel.Internal(err, "lock the handles")
		}
	}
	if err := holdHandles(ctx, tx, d, del, vault); err != nil {
		return err
	}
	// The admin log keeps that a handle was taken from this account, not which.
	q := "UPDATE admin_log SET detail = '' WHERE action = 'handle-remove' AND target = " + placeholder(d, 1) //nolint:gosec // only a placeholder is joined
	if _, err := tx.ExecContext(ctx, q, string(del.Owner)); err != nil {
		return kernel.Internal(err, "forget the handles taken from the account")
	}
	for _, table := range handleTables {
		q := "DELETE FROM " + table + " WHERE owner_id = " + placeholder(d, 1) //nolint:gosec // table comes from the fixed list
		if _, err := tx.ExecContext(ctx, q, string(del.Owner)); err != nil {
			return kernel.Internal(err, "delete account rows in %s", table)
		}
	}
	return nil
}

// holdHandles keeps the handles of an account about to be deleted from
// others for a while, as hashes that name nobody.
func holdHandles(ctx context.Context, tx *sql.Tx, d Dialect, del account.Deletion, vault *Vault) error {
	id, at := string(del.Owner), del.Log.At
	var handle string
	err := tx.QueryRowContext(ctx, "SELECT handle FROM share_profiles WHERE owner_id = "+placeholder(d, 1), id).Scan(&handle)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return kernel.Internal(err, "read the account's handle")
	}
	// One changed before is held as long as it was; one taken away, for good.
	q := "UPDATE share_old_handles SET owner_id = '', handle = '' WHERE owner_id = " + placeholder(d, 1) + //nolint:gosec // only placeholders are joined
		" AND (held_until = 0 OR held_until > " + placeholder(d, 2) + ")"
	if _, err := tx.ExecContext(ctx, q, id, at.UnixMilli()); err != nil {
		return kernel.Internal(err, "hold the account's old handles")
	}
	if handle == "" {
		return nil
	}
	secret, err := handleSecret(ctx, tx, d, vault)
	if err != nil {
		return err
	}
	q = "INSERT INTO share_old_handles (id, key_hash, owner_id, handle, why, ended_at, held_until) VALUES (" + placeholder(d, 1) + ", " +
		placeholder(d, 2) + ", '', '', 'deleted', " + placeholder(d, 3) + ", " + placeholder(d, 4) + ")"
	_, err = tx.ExecContext(ctx, q, kernel.NewID("oh"), HashHandle(secret, handle), at.UnixMilli(), at.Add(sharingdomain.HandleHeldFor).UnixMilli())
	if err != nil {
		return kernel.Internal(err, "hold the account's handle")
	}
	return nil
}

// handleSecret is the key of HashHandle, made the first time.
func handleSecret(ctx context.Context, tx *sql.Tx, d Dialect, vault *Vault) (string, error) {
	q := "INSERT INTO settings (key, value) VALUES (" + placeholder(d, 1) + ", " + placeholder(d, 2) + ") ON CONFLICT (key) DO NOTHING" //nolint:gosec // only placeholders are joined
	if _, err := tx.ExecContext(ctx, q, HandleSecret, vault.Seal("settings:"+HandleSecret, kernel.NewSecret(""))); err != nil {
		return "", kernel.Internal(err, "keep the handles' key")
	}
	var v string
	err := tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = "+placeholder(d, 1), HandleSecret).Scan(&v)
	if err != nil {
		return "", kernel.Internal(err, "read the handles' key")
	}
	return vault.Open("settings:"+HandleSecret, v)
}
