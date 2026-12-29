package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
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

func renewMentionRules(ctx context.Context, db *sql.DB, engine string, m migration, wait time.Duration) error {
	first := firstMentionRules[engine]
	isFirst := func(q rowQuerier) (bool, error) {
		var n int
		err := q.QueryRowContext(ctx, first.find).Scan(&n)
		return n > 0, err
	}
	if old, err := isFirst(db); err != nil || !old {
		return err
	}
	_, now, ok := strings.Cut(string(m.body), mentionRulesMark)
	if !ok {
		return fmt.Errorf("%s has no triggers", m.name)
	}
	err := alone(ctx, db, engine, wait, func(tx *sql.Tx) error {
		// Another start may have renewed them while this one waited.
		if old, err := isFirst(tx); err != nil || !old {
			return err
		}
		for _, step := range []string{first.drop, "--" + now} {
			if _, err := tx.ExecContext(ctx, step); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("renew the triggers of %s: %w", m.name, err)
	}
	return nil
}
