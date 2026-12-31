// Cursors, an agent session's place in its inbox, whose session is gone. A
// cursor names only its session, so nothing says any more whose it was.

package sqlstore

import (
	"context"
	"database/sql"
	"errors"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const sessionGone = "NOT EXISTS (SELECT 1 FROM agent_sessions s WHERE s.id = session_cursors.session_id)"

// runCursors goes through the next pages of cursors and deletes those without
// a session, each page in one step. A page without any takes no step.
func (l *LeftBehind) runCursors(ctx context.Context, run *leftRun) error {
	var errs []error
	for range l.Limits.Steps {
		last, n, gone, err := l.nextCursors(ctx)
		if err != nil {
			return errors.Join(append(errs, kernel.Internal(err, "look for cursors without a session"))...)
		}
		if len(gone) > 0 {
			if run.steps == 0 || ctx.Err() != nil {
				return errors.Join(append(errs, ctx.Err())...)
			}
			run.steps--
			if err := l.cursorStep(ctx, gone, run); err != nil {
				errs = append(errs, err)
			}
		}
		if n < l.Limits.Rows {
			l.cursor = ""
			break
		}
		l.cursor = last
	}
	return errors.Join(errs...)
}

// nextCursors reads the next page: its last session, how many it has, and
// which of their sessions are gone.
func (l *LeftBehind) nextCursors(ctx context.Context) (last string, n int, gone []string, err error) {
	err = eachRow(ctx, l.read, bind(l.d, "SELECT session_id, "+sessionGone+" FROM session_cursors WHERE session_id > ? ORDER BY session_id LIMIT ?"),
		[]any{l.cursor, l.Limits.Rows}, func(rows *sql.Rows) error {
			var isGone bool
			if err := rows.Scan(&last, &isGone); err != nil {
				return err
			}
			if n++; isGone {
				gone = append(gone, last)
			}
			return nil
		})
	return last, n, gone, err
}

// cursorStep deletes these cursors in one transaction, but for sessions that
// turn out to be there.
func (l *LeftBehind) cursorStep(ctx context.Context, sessions []string, run *leftRun) error {
	in, args := inList(sessions)
	var deleted int64
	err := l.inTx(ctx, func(tx Execer) error {
		res, err := tx.ExecContext(ctx, bind(l.d, "DELETE FROM session_cursors WHERE session_id"+in+" AND "+sessionGone), args...)
		if err != nil {
			return err
		}
		deleted, err = res.RowsAffected()
		return err
	})
	if err != nil {
		return kernel.Internal(err, "delete the cursors of sessions that are gone")
	}
	run.rows += int(deleted)
	return nil
}
