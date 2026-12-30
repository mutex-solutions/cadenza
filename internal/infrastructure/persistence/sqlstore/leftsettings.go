// Settings of deleted accounts that a change on its way stored after the
// deletion. The account is in the middle of a setting's key, which no index
// finds, so the settings are gone through page by page.

package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// runSettings goes through the next pages of settings and deletes those of
// deleted accounts, each page in one step. A page without any takes no step.
func (l *LeftBehind) runSettings(ctx context.Context, run *leftRun) error {
	var errs []error
	for range l.Limits.Steps {
		keys, err := l.nextSettings(ctx)
		if err != nil {
			return errors.Join(append(errs, kernel.Internal(err, "read the settings"))...)
		}
		left, err := l.settingsLeft(ctx, keys)
		if err != nil {
			return errors.Join(append(errs, kernel.Internal(err, "look for settings of deleted accounts"))...)
		}
		if len(left) > 0 {
			if run.steps == 0 || ctx.Err() != nil {
				return errors.Join(append(errs, ctx.Err())...)
			}
			run.steps--
			if err := l.settingsStep(ctx, left, run); err != nil {
				errs = append(errs, err)
			}
		}
		if len(keys) < l.Limits.Rows {
			l.key = ""
			break
		}
		l.key = keys[len(keys)-1]
	}
	return errors.Join(errs...)
}

// nextSettings are the keys of the next page.
func (l *LeftBehind) nextSettings(ctx context.Context) (keys []string, err error) {
	err = eachRow(ctx, l.read, bind(l.d, "SELECT key FROM settings WHERE key > ? ORDER BY key LIMIT ?"), []any{l.key, l.Limits.Rows}, func(rows *sql.Rows) error {
		var key string
		err := rows.Scan(&key)
		keys = append(keys, key)
		return err
	})
	return keys, err
}

// settingsLeft are the keys of deleted accounts, by account. The log is asked
// only about accounts that aren't there.
func (l *LeftBehind) settingsLeft(ctx context.Context, keys []string) (map[string][]string, error) {
	left := map[string][]string{}
	for _, key := range keys {
		if id := settingAccount(key); id != "" {
			left[id] = append(left[id], key)
		}
	}
	there, err := l.which(ctx, l.read, leftThere, accountsOf(left))
	if err != nil {
		return nil, err
	}
	for id := range there {
		delete(left, id)
	}
	gone, err := l.which(ctx, l.read, []string{"SELECT target FROM admin_log WHERE action IN ('delete', 'delete-self') AND target"}, accountsOf(left))
	if err != nil {
		return nil, err
	}
	for id := range left {
		if !gone[id] {
			delete(left, id)
		}
	}
	return left, nil
}

func accountsOf(settings map[string][]string) []string {
	ids := make([]string, 0, len(settings))
	for id := range settings {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// settingsStep deletes these settings in one transaction, but for accounts
// that turn out to be in use under their locks.
func (l *LeftBehind) settingsStep(ctx context.Context, left map[string][]string, run *leftRun) error {
	ids := accountsOf(left)
	owners := make([]kernel.OwnerID, len(ids))
	for i, id := range ids {
		owners[i] = kernel.OwnerID(id)
	}
	var used map[string]bool
	var deleted int64
	err := l.inTx(ctx, func(tx Execer) (err error) {
		if err := LockAccounts(ctx, tx, l.d, owners...); err != nil {
			return err
		}
		if used, err = l.which(ctx, tx, leftInUse, ids); err != nil {
			return err
		}
		var keys []string
		for _, id := range ids {
			if !used[id] {
				keys = append(keys, left[id]...)
			}
		}
		if len(keys) == 0 {
			return nil
		}
		in, args := inList(keys)
		gone, err := tx.ExecContext(ctx, bind(l.d, "DELETE FROM settings WHERE key"+in), args...)
		if err != nil {
			return err
		}
		deleted, err = gone.RowsAffected()
		return err
	})
	if err != nil {
		return kernel.Internal(err, "delete the settings deleted accounts left")
	}
	run.rows += int(deleted)
	for _, id := range ids {
		run.kept[id] = used[id]
	}
	return nil
}
