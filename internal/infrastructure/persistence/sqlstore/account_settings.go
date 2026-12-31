// The settings table holds the server's own settings and, under keys of the
// form "name:<account id>" or "name:<account id>:more", what an account keeps
// there: synced settings, its sender name, the senders it accepted, which
// files it opened and where they came from. The links to counter-notices are
// under "name:<hash>" and "name:<report id>" (store/legal.go).

package sqlstore

import (
	"context"
	"database/sql"
	"strings"
)

// settingAccount is the account a settings key belongs to; "" for the
// server's own settings.
func settingAccount(key string) string {
	_, rest, _ := strings.Cut(key, ":")
	id, _, _ := strings.Cut(rest, ":")
	return id
}

// UpdateCheckSchedule is the settings row with the update check's schedule. A
// restore deletes it, so that the server waits a whole day again before it
// asks; the id and the switch stay as they were in the backup.
const UpdateCheckSchedule = "update_check_wait"

// KeyRequestsRestored is how a request for a key ended that was open in the
// backup a database was restored from.
const KeyRequestsRestored = "restored"

// ForgetUpdateSchedule is the statement a restore runs, on both engines.
const ForgetUpdateSchedule = "DELETE FROM settings WHERE key = '" + UpdateCheckSchedule + "'"

// deleteAccountSettings deletes every setting of one account.
func deleteAccountSettings(ctx context.Context, tx *sql.Tx, d Dialect, id string) error {
	keys, err := accountSettings(ctx, tx, d, id)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if _, err := tx.ExecContext(ctx, "DELETE FROM settings WHERE key = "+placeholder(d, 1), key); err != nil { //nolint:gosec // only a placeholder is concatenated
			return Fault(err, "delete the account's settings")
		}
	}
	return nil
}

// accountSettings are the keys of one account's settings. LIKE only narrows
// the rows (an id holds "_", which matches any character there, and may be
// the start of another id); settingAccount decides.
func accountSettings(ctx context.Context, tx *sql.Tx, d Dialect, id string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT key FROM settings WHERE key LIKE "+placeholder(d, 1), "%:"+id+"%") //nolint:gosec // only a placeholder is concatenated
	if err != nil {
		return nil, Fault(err, "list the account's settings")
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, Fault(err, "list the account's settings")
		}
		if settingAccount(key) == id {
			out = append(out, key)
		}
	}
	return out, rows.Err()
}
