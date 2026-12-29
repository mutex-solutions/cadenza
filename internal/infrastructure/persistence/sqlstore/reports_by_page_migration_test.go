package sqlstore

import (
	"database/sql"
	"fmt"
	"testing"
)

// Reports from before the database knew their page get it from their path, as
// new ones do: a file's is its page's.
func TestReportsGetTheirPage(t *testing.T) {
	want := map[string]string{
		"/p/abc": "/p/abc", "/p/abc/files/x": "/p/abc", "/p/abc/": "/p/abc", "/s/a_b/files/x/y": "/s/a_b", "/l/ngày": "/l/ngày",
		"/page": "/page", "/": "/", "": "", "odd": "odd",
	}
	eachEngine(t, "cadenza_reports_by_page_test", func(t *testing.T, d *sql.DB, engine string) {
		if err := MigrateTo(t.Context(), d, engine, 87); err != nil {
			t.Fatal(err)
		}
		add := func(prefix string) {
			for path := range want {
				exec(t, d, engine, fmt.Sprintf(`INSERT INTO reports (id, reason, path, name, email, details, status, created_at)
					VALUES ('%s', 'other', '%s', 'Ana', 'ana@example.com', 'bad', 'received', 1)`, prefix+path, path))
			}
		}
		add("old")
		if err := Migrate(t.Context(), d, engine); err != nil {
			t.Fatal(err)
		}
		add("new")
		rows, err := d.QueryContext(t.Context(), `SELECT path, page_start FROM reports`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		n := 0
		for ; rows.Next(); n++ {
			var path, page string
			if err := rows.Scan(&path, &page); err != nil {
				t.Fatal(err)
			}
			if page != want[path] {
				t.Errorf("%q is on the page %q, want %q", path, page, want[path])
			}
		}
		if err := rows.Err(); err != nil || n != 2*len(want) {
			t.Fatalf("%d reports, %v", n, err)
		}
	})
}
