package sqlstore

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

// What the library reads of a copy follows the copy, for copies from before
// the upgrade too, and a search never opens a copy's content.
func TestCopyHeads(t *testing.T) {
	eachEngine(t, "cadenza_copy_heads_test", func(t *testing.T, d *sql.DB, engine string) {
		if err := MigrateTo(context.Background(), d, engine, 59); err != nil {
			t.Fatal(err)
		}
		h := heads{t: t, d: d, engine: engine}
		h.add("c_old", `{"title":"Old pier","kind":"post"}`, `{"source":"https://a","artifact_id":"t_1","version":2}`)
		h.add("c_odd", "not JSON", "")
		if err := Migrate(context.Background(), d, engine); err != nil {
			t.Fatal(err)
		}
		h.add("c_new", `{"title":"New quay"}`, `{}`)
		h.want("c_old", "https://a t_1 2 Old pier 1 0")
		h.want("c_odd", "  0  1 0")
		h.want("c_new", "  0 New quay 1 0")
		exec(t, d, engine, `UPDATE copies SET content = '{"title":"Old mole","kind":"post","version":4}', origin = '{"source":"https://a","artifact_id":"t_1","version":3}', updated_at = 5 WHERE id = 'c_old'`)
		h.want("c_old", "https://a t_1 3 Old mole 5 0")
		exec(t, d, engine, `UPDATE copies SET removed_at = 7 WHERE id = 'c_new'`)
		h.want("c_new", "  0 New quay 1 7")
		exec(t, d, engine, `UPDATE copies SET content = '{}' WHERE id = 'c_new'`)
		h.want("c_new", "  0  1 7")
		exec(t, d, engine, `DELETE FROM copies WHERE id = 'c_new'`)
		h.want("c_new", "")

		exec(t, d, engine, `INSERT INTO share_profiles (owner_id, handle, name, email, who_can_send) VALUES ('ana', 'ana-t', 'Ana', '', '')`)
		// Without the copies themselves the library still has their rows.
		exec(t, d, engine, `ALTER TABLE copies RENAME TO copies_away`)
		query, args := SharedPageSQL(h.dialect(), "bao", nil, 0)
		if got := h.lines(query, args...); got != "c_old slug-c_old Old mole post 4 1 5 ana ana-t Ana 0\nc_odd slug-c_odd   0 1 1 ana ana-t Ana 0" {
			t.Errorf("the rows a search goes through, which counts them itself: %q", got)
		}
		query, args = SharedPageSQL(h.dialect(), "bao", nil, 1)
		if got := h.lines(query, args...); got != "c_old slug-c_old Old mole post 4 1 5 ana ana-t Ana 2" {
			t.Errorf("a page of one row, with how many there are: %q", got)
		}
		query, args = SharedCountSQL(h.dialect(), "bao")
		if got := h.lines(query, args...); got != "2" {
			t.Errorf("accepted copies: %s", got)
		}
	})
}

type heads struct {
	t      *testing.T
	d      *sql.DB
	engine string
}

func (h heads) dialect() Dialect {
	if h.engine == "postgres" {
		return Postgres
	}
	return SQLite
}

func (h heads) add(id, content, origin string) {
	h.t.Helper()
	exec(h.t, h.d, h.engine, `INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
		VALUES ('`+id+`', 'ana', 'slug-`+id+`', 'person', '`+content+`', '`+origin+`', '', 'k', 1, 1)`)
	exec(h.t, h.d, h.engine, `INSERT INTO copy_recipients (copy_id, person_id, state, prev_state, opened_at, created_at, updated_at)
		VALUES ('`+id+`', 'bao', 'accepted', '', 0, 1, 1)`)
}

func (h heads) want(id, want string) {
	h.t.Helper()
	if want != "" {
		want = "ana k slug-" + id + " " + want
	}
	got := h.lines(`SELECT owner_id, key_id, slug, source, artifact_id, version, title, updated_at, COALESCE(removed_at, 0)
		FROM copy_heads WHERE copy_id = '` + id + `'`)
	if got != want {
		h.t.Errorf("%s: %q, want %q", id, got, want)
	}
}

// lines are a query's rows, a line each, with a space between the columns.
func (h heads) lines(query string, args ...any) string {
	h.t.Helper()
	rows, err := h.d.QueryContext(context.Background(), query, args...)
	if err != nil {
		h.t.Fatalf("%v: %s", err, query)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		h.t.Fatal(err)
	}
	var out []string
	for rows.Next() {
		cells, dest := make([]string, len(cols)), make([]any, len(cols))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			h.t.Fatal(err)
		}
		out = append(out, strings.Join(cells, " "))
	}
	if err := rows.Err(); err != nil {
		h.t.Fatal(err)
	}
	return strings.Join(out, "\n")
}
