package sqlstore

import (
	"database/sql"
	"fmt"
	"testing"
)

// Reports from before the text was kept once a version keep their own, also
// when the upgrade stopped halfway and starts again.
func TestReportsKeepTheirOwnText(t *testing.T) {
	eachEngine(t, "cadenza_report_text_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := t.Context()
		if err := MigrateTo(ctx, d, engine, 89); err != nil {
			t.Fatal(err)
		}
		for i := range 3 {
			exec(t, d, engine, fmt.Sprintf(`INSERT INTO reports (id, reason, path, name, email, details, status, created_at, shown_title, shown_summary, shown_version, shown_at)
				VALUES ('rp_%d', 'other', '/p/abc', 'Ana', 'ana@example.com', 'bad', 'received', %d, 'Page', 'The text', 4, 9)`, i, i))
		}
		body, err := schemaFS.ReadFile("schema/" + engine + "/0090_report_text_once.sql")
		if err != nil {
			t.Fatal(err)
		}
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			t.Fatal(err)
		}
		if err := tx.Rollback(); err != nil { // the server was stopped here
			t.Fatal(err)
		}
		for range 2 {
			if err := Migrate(ctx, d, engine); err != nil {
				t.Fatal(err)
			}
		}
		var n int
		if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM reports WHERE shown_summary = 'The text' AND text_from = ''`).Scan(&n); err != nil || n != 3 {
			t.Fatalf("%d of 3 reports have their own text, %v", n, err)
		}
	})
}
