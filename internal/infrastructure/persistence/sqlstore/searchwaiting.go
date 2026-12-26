// SQLite's word index has one row per artifact with all its words, and writing
// that row costs more than storing a short text. So a transaction that changes
// an artifact's title or places only marks it as waiting (the triggers of
// schema 0065 do so for a title, and for what is deleted); the server writes
// the row a moment later, once however often the artifact changed. The mark is
// stored together with the text, so a crash loses neither. Until a row is
// written, a search passes over it and reads the words it is made of
// (sqlBuilder.orWaiting), so nothing is missing and nothing old is found.

package sqlstore

import (
	"context"
	"database/sql"
	"time"
)

const (
	// waitingPause is how long the marks of several writes are gathered.
	waitingPause = 300 * time.Millisecond
	// waitingRest is how many times as long as writing a row took the others
	// have the one writer before the next, while there are other writes. A row
	// takes about half a millisecond.
	waitingRest = 10
	// waitingMark begins a mark, a row of search_read, before the artifact's
	// id: that table has one short key and nothing else to write.
	waitingMark = "waiting:"
	// waitingFrom are the marks and their artifacts x. A mark whose artifact
	// was deleted finds none.
	waitingFrom = ` FROM search_read w CROSS JOIN threads x ON x.id = substr(w.thread_id, 9)
WHERE w.thread_id >= 'waiting:' AND w.thread_id < 'waiting;'`
)

// WaitingKeys lists the rows of the word index that are out of date.
const WaitingKeys = `SELECT x.search_key` + waitingFrom

// Soon says that a transaction may have left artifacts waiting: Run looks, and
// writes their rows within a second.
func (f *SearchFill) Soon() {
	select {
	case f.soon <- struct{}{}:
	default:
	}
}

// writeWaiting writes the rows of the waiting artifacts, each in a transaction
// of its own: many in one cost as much, and other writes would wait for all.
// It rests longer between them while there are other writes, and catches up
// after.
func (f *SearchFill) writeWaiting(ctx context.Context) error {
	if f.d != SQLite {
		return nil
	}
	for {
		list, err := f.waiting(ctx)
		if err != nil || len(list) == 0 {
			return err
		}
		for _, id := range list {
			start := time.Now()
			if err := f.inTx(ctx, func(tx *sql.Tx) error { return writeDoc(ctx, tx, id) }); err != nil {
				return err
			}
			// A write that met this one gets its turn, and is noticed, in the
			// first rest.
			took := time.Since(start)
			if err := sleep(ctx, took); err != nil {
				return err
			}
			select {
			case <-f.soon:
				if err := sleep(ctx, (waitingRest-1)*took); err != nil {
					return err
				}
			default:
			}
		}
	}
}

// waiting lists the artifacts whose row is out of date, and deleted ones.
func (f *SearchFill) waiting(ctx context.Context) ([]string, error) {
	rows, err := f.read.QueryContext(ctx, `SELECT substr(thread_id, 9) FROM search_read WHERE thread_id >= 'waiting:' AND thread_id < 'waiting;'`)
	if err != nil {
		return nil, err
	}
	var list []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, id)
	}
	return list, closeRows(rows)
}

// writeDoc writes the artifact's row of the word index again, with its title
// and its places. It waits no longer then.
func writeDoc(ctx context.Context, x Execer, threadID string) error {
	if _, err := x.ExecContext(ctx, `DELETE FROM search_read WHERE thread_id = ?`, waitingMark+threadID); err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM threads_search WHERE rowid = (SELECT search_key FROM threads WHERE id = ?)`,
		`INSERT INTO threads_search (rowid, words) SELECT doc, words FROM search_docs WHERE thread_id = ?`,
	} {
		if _, err := x.ExecContext(ctx, q, threadID); err != nil {
			return err
		}
	}
	return nil
}

// sleep waits for d, or for ctx to end.
func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
