package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Version 74 was changed before its release. A server that ran main in between
// has its first triggers. They are recognized by one that is gone since, and
// all of them are made again as the file has them now; what the owner allowed
// stays. Later migrations then find the same schema everywhere.

const (
	mentionRules     = 74
	mentionRulesMark = "\n-- triggers"
)

var firstMentionRules = map[string]struct{ find, drop string }{
	"sqlite": {`SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND name = 'mention_take_back'`,
		`DROP TRIGGER mention_allow; DROP TRIGGER mention_remove; DROP TRIGGER mention_block; DROP TRIGGER mention_take_back;
DROP TRIGGER mention_off_new; DROP TRIGGER mention_off; DROP TRIGGER mention_reader_out;`},
	"postgres": {`SELECT COUNT(*) FROM pg_trigger WHERE tgname = 'mention_take_back' AND tgrelid = to_regclass('sent_copies')`,
		`DROP FUNCTION mention_allow() CASCADE; DROP FUNCTION mention_remove() CASCADE; DROP FUNCTION mention_take_back() CASCADE;
DROP FUNCTION mention_off() CASCADE; DROP FUNCTION mention_reader_out() CASCADE;`},
}

func renewMentionRules(ctx context.Context, db *sql.DB, engine string, m migration) (err error) {
	first := firstMentionRules[engine]
	var n int
	if err := db.QueryRowContext(ctx, first.find).Scan(&n); err != nil || n == 0 {
		return err
	}
	_, now, ok := strings.Cut(string(m.body), mentionRulesMark)
	if !ok {
		return fmt.Errorf("%s has no triggers", m.name)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(fmt.Errorf("renew the triggers of %s: %w", m.name, err), tx.Rollback())
		}
	}()
	for _, step := range []string{first.drop, "--" + now} {
		if _, err := tx.ExecContext(ctx, step); err != nil {
			return err
		}
	}
	return tx.Commit()
}
