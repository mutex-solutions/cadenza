package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// ConfigureSecrets runs under the writer claim, before any repositories escape.
func (s *Store) ConfigureSecrets(ctx context.Context, oldKey, newKey []byte, renew map[string]string) error {
	old, err := sqlstore.NewVault(oldKey)
	if err != nil {
		return err
	}
	next, err := sqlstore.NewVault(newKey)
	if err != nil {
		return err
	}
	err = s.runTx(ctx, func(r *repo) error {
		if err := sqlstore.Rewrap(ctx, r.tx, s.dialect, old, next); err != nil {
			return err
		}
		r.vault = next
		for k, v := range renew {
			if !sqlstore.SecretSetting(k) && k != "vapid_public" {
				return errors.New("unknown server key")
			}
			if k == sqlstore.HandleSecret {
				// Deleted accounts leave no name to hash again with a new key.
				var history bool
				if err := r.tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM share_old_handles)").Scan(&history); err != nil {
					return err
				}
				if history {
					return kernel.Conflict("cannot renew handle_hash_key while former handles are on record")
				}
			}
			if err := r.q.SetSetting(ctx, db.SetSettingParams{Key: k, Value: r.setting(k, v)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.vault = next
	}
	return err
}

func openRows[Row, Value any](rows []Row, open func(Row) (*Value, error)) ([]Value, error) {
	out := make([]Value, 0, len(rows))
	for _, row := range rows {
		value, err := open(row)
		if err != nil {
			return nil, err
		}
		out = append(out, *value)
	}
	return out, nil
}

func (r *repo) setting(key, value string) string {
	if sqlstore.SecretSetting(key) {
		return r.vault.Seal("settings:"+key, value)
	}
	return value
}

// Random nonces rule out equality in SQL. Include disabled devices so that
// registering the same subscription again can enable its original row.
func (r *repo) deviceForToken(ctx context.Context, owner kernel.OwnerID, provider, token string) (string, error) {
	rows, err := r.read.QueryContext(ctx, `SELECT id,token FROM devices WHERE owner_id=$1 AND provider=$2`, string(owner), provider)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id, value string
		if err := rows.Scan(&id, &value); err != nil {
			return "", err
		}
		plain, err := r.vault.Open("devices:"+id, value)
		if err != nil {
			return "", err
		}
		if plain == token {
			return id, nil
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return "", notFound(sql.ErrNoRows, "device")
}
