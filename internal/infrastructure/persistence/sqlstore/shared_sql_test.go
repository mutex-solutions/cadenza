package sqlstore

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A page of the copies a person accepted has its own rows only, and a copy
// whose content isn't JSON doesn't stop it.
func TestSharedPageHasOnlyItsOwnRows(t *testing.T) {
	eachEngine(t, "cadenza_shared_page_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct{ id, content, at string }{
			{"c1", "not JSON", "1"},
			{"c2", `{"title":"Two"}`, "2"},
			{"c3", `{"title":"Three"}`, "3"},
			{"c4", `{"title":"Four"}`, "3"},
		} {
			exec(t, d, engine, `INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
				VALUES ('`+c.id+`', 'ana', '`+c.id+`', 'person', '`+c.content+`', '{}', '', '', 1, `+c.at+`)`)
			exec(t, d, engine, `INSERT INTO copy_recipients (copy_id, person_id, state, prev_state, opened_at, created_at, updated_at)
				VALUES ('`+c.id+`', 'bao', 'accepted', '', 0, 1, 1)`)
		}
		dialect := SQLite
		if engine == "postgres" {
			dialect = Postgres
		}
		titles := func(after *library.Cursor, limit int) []string {
			t.Helper()
			query, args := SharedPageSQL(dialect, "bao", after, limit)
			rows, err := d.QueryContext(ctx, query, args...)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var out []string
			for rows.Next() {
				var id, slug, title, kind, owner, handle, name string
				var version, created, updated, total int64
				if err := rows.Scan(&id, &slug, &title, &kind, &version, &created, &updated, &owner, &handle, &name, &total); err != nil {
					t.Fatal(err)
				}
				out = append(out, title)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			return out
		}
		if got := titles(nil, 3); !slices.Equal(got, []string{"Four", "Three", "Two"}) {
			t.Errorf("first page: %q", got)
		}
		if got := titles(&library.Cursor{UpdatedAt: 3, ID: "c4"}, 2); !slices.Equal(got, []string{"Three", "Two"}) {
			t.Errorf("after c4: %q", got)
		}
	})
}
