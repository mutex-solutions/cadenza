package sqlstore

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

// catalogUsesPosted and catalogUsesWant are content of every kind and the uses in it, as SQL
// that is the same on both engines.
var catalogUsesPosted = []string{
	`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at) VALUES
	 ('p_1', 'o_1', 't_1', 1, '', '', '', 's', 'r1', 10), ('p_2', 'o_1', 't_1', 2, '', '', '', 's', 'r2', 20), ('p_3', 'o_2', 't_2', 1, '', '', '', 's', 'r3', 30)`,
	`INSERT INTO attachments (post_id, idx, template, version, data, view, file) VALUES
	 ('p_1', 0, 'report', 1, '{}', '{"slots":[{"block":"text"},{"block":{"name":"day-card","version":1}},{"block":{"name":"week-card","version":1}}]}', ''),
	 ('p_1', 1, '', 0, '', '', '{"name":"a","block":{"name":"lone-card","version":1}}'),
	 ('p_2', 0, 'report', 1, '{"block":{"name":"not-shown"}}', '{}', 'nor this'),
	 ('p_2', 1, 'day-card', 1, '{}', '{"slots":[{"block":{"name":"day-card","version":2}}]}', ''),
	 ('p_2', 2, '', 0, '', '{"value":"\"block\":{\"name\":\"only-text\"}"}', ''),
	 ('p_3', 0, 'report', 1, '{}', '', '')`,
}

const catalogUsesWant = "o_1 day-card t_1 20, o_1 lone-card t_1 10, o_1 report t_1 20, o_1 week-card t_1 10, o_2 report t_2 30"

// Old attachments can contain arbitrary text where a catalog name belongs.
// It must not make a PostgreSQL index entry too large to build or insert.
func TestCatalogUsesSkipOversizedNames(t *testing.T) {
	var name strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&name, "x%d", i)
	}
	odd := fmt.Sprintf(`INSERT INTO attachments (post_id, idx, template, version, data, view, file) VALUES
	 ('p_1', 3, '%[1]s', 1, '{}', '{"block":{"name":"kept"}}', ''),
	 ('p_1', 4, 'report', 1, '{}', '{"block":{"name":"%[1]s"}}', ''),
	 ('p_1', 5, '', 0, '', '', '{"block":{"name":"%[1]s"}}')`, name.String())
	eachEngine(t, "cadenza_catalog_names_test", func(t *testing.T, d *sql.DB, engine string) {
		if err := MigrateTo(t.Context(), d, engine, 79); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, catalogUsesPosted[0], odd)
		if err := Migrate(t.Context(), d, engine); err != nil {
			t.Fatal(err)
		}
		check := func() {
			t.Helper()
			var n int
			var first, last string
			if err := d.QueryRowContext(t.Context(), `SELECT COUNT(*), MIN(name), MAX(name) FROM catalog_uses`).Scan(&n, &first, &last); err != nil {
				t.Fatal(err)
			}
			if n != 2 || first != "kept" || last != "report" {
				t.Fatalf("want just kept and report, got %d uses from %.40q to %.40q", n, first, last)
			}
		}
		check()
		exec(t, d, engine, `DELETE FROM attachments`, `DELETE FROM posts`, catalogUsesPosted[0], odd)
		check()
	})
}

// The upgrade finds the uses in what was posted before it, and the triggers
// find the same in what is posted after it.
func TestCatalogUsesMigration(t *testing.T) {
	eachEngine(t, "cadenza_catalog_uses_test", func(t *testing.T, d *sql.DB, engine string) {
		check := func(when, want string) {
			t.Helper()
			rows, err := d.QueryContext(t.Context(), `SELECT owner_id, name, thread_id, used_at FROM catalog_uses ORDER BY owner_id, name`)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var got []string
			for rows.Next() {
				var owner, name, thread string
				var at int64
				if err := rows.Scan(&owner, &name, &thread, &at); err != nil {
					t.Fatal(err)
				}
				got = append(got, fmt.Sprint(owner, " ", name, " ", thread, " ", at))
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if s := strings.Join(got, ", "); s != want {
				t.Errorf("%s:\n got %s\nwant %s", when, s, want)
			}
		}
		if err := MigrateTo(t.Context(), d, engine, 79); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, catalogUsesPosted...)
		if err := Migrate(t.Context(), d, engine); err != nil {
			t.Fatal(err)
		}
		check("after the upgrade", catalogUsesWant)
		exec(t, d, engine, `DELETE FROM attachments`, `DELETE FROM posts`)
		check("after a purge", "")
		exec(t, d, engine, catalogUsesPosted...)
		check("posted after the upgrade", catalogUsesWant)
	})
}
