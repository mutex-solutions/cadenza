package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
)

// PeopleWords is what a person is found by: the words of their handle and name
// without accents, each after a space. A name with an @ in it may be somebody's
// address, and finds nobody.
func PeopleWords(handle, name string) string {
	if strings.Contains(name, "@") {
		name = ""
	}
	var out strings.Builder
	for _, w := range searchtext.Words(searchtext.Plain(handle + " " + name)) {
		out.WriteString(" " + w)
	}
	return out.String()
}

// maxPeopleWords is how many words of a query the database looks for. The
// caller looks for the others in what it finds.
const maxPeopleWords = 8

// FindPeopleSQL lists the profiles with a live handle after a handle whose
// words start with the ones asked for, by handle. Who blocked viewer is always
// among them: viewer knows them by the name they had then, which is not here.
func FindPeopleSQL(d Dialect, viewer string, words []string, after string, limit int) (string, []any) {
	b := &sqlBuilder{d: d}
	q := `SELECT p.owner_id, p.handle, p.name, p.email, p.who_can_send, p.kept, p.kept_from, p.asked, p.changed_at, p.taken
FROM share_profiles p WHERE p.handle <> '' AND p.handle > ` + b.arg(after)
	if words = words[:min(len(words), maxPeopleWords)]; len(words) > 0 {
		has := make([]string, 0, len(words))
		for _, w := range words { // letters, digits and signs: none that LIKE reads as another
			has = append(has, `p.search_words LIKE `+b.arg("% "+w+"%"))
		}
		q += ` AND (` + strings.Join(has, " AND ") + `
  OR p.owner_id IN (SELECT b.owner_id FROM share_blocks b WHERE b.person_id = ` + b.arg(viewer) + `))`
	}
	q += ` ORDER BY p.handle LIMIT ` + b.arg(limit)
	return b.finish(q), b.args
}

// makePeopleWords fills made_people_words, which the file reads and drops.
func makePeopleWords(ctx context.Context, tx *sql.Tx, engine string) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE made_people_words (owner_id TEXT PRIMARY KEY, words TEXT NOT NULL)`); err != nil {
		return err
	}
	d := SQLite
	if engine == "postgres" {
		d = Postgres
	}
	for after := ""; ; {
		var values []any
		err := eachRow(ctx, tx, rebind(engine, fmt.Sprintf(`SELECT owner_id, handle, name FROM share_profiles WHERE owner_id > ? ORDER BY owner_id LIMIT %d`, wordsBatch)),
			[]any{after}, func(rows *sql.Rows) error {
				var handle, name string
				if err := rows.Scan(&after, &handle, &name); err != nil {
					return err
				}
				values = append(values, after, PeopleWords(handle, name))
				return nil
			})
		if err != nil || len(values) == 0 {
			return err
		}
		rows := make([]string, 0, len(values)/2)
		for n := 1; n <= len(values); n += 2 {
			rows = append(rows, "("+placeholder(d, n)+", "+placeholder(d, n+1)+")")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO made_people_words (owner_id, words) VALUES `+strings.Join(rows, ", "), values...); err != nil { //nolint:gosec // only placeholders are joined; values are bound
			return err
		}
	}
}
