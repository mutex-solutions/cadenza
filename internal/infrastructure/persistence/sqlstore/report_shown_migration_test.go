package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Reports from before the page's content was kept stay as they were, and say
// with version 0 that nothing was kept, on both engines.
func TestReportsBeforeTheirContentWasKept(t *testing.T) {
	eachEngine(t, "cadenza_report_shown_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 58); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO reports (id, reason, path, name, email, details, status, created_at)
			VALUES ('rp_page', 'phishing', '/p/x', 'Ana', 'ana@example.com', 'bad', 'received', 1)`)
		exec(t, d, engine, `INSERT INTO account_reports (id, kind, account_id, target_ref, title, reason, reporter, snapshot, status, handled_by, note, created_at)
			VALUES ('rp_copy', 'copy', 'o', 'c', 't', 'r', 'bao', 'Plan', 'open', '', '', 1)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		var status, title, summary, snapshot string
		var version, at, seen, copyAt, copySeen int64
		if err := d.QueryRowContext(ctx, `SELECT status, shown_title, shown_summary, shown_version, shown_at, seen_version FROM reports`).
			Scan(&status, &title, &summary, &version, &at, &seen); err != nil {
			t.Fatal(err)
		}
		if status != "received" || title != "" || summary != "" || version != 0 || at != 0 || seen != 0 {
			t.Errorf("old page report: %q %q %q %d %d %d", status, title, summary, version, at, seen)
		}
		if err := d.QueryRowContext(ctx, `SELECT snapshot, shown_at, seen_version FROM account_reports`).Scan(&snapshot, &copyAt, &copySeen); err != nil {
			t.Fatal(err)
		}
		if snapshot != "Plan" || copyAt != 0 || copySeen != 0 {
			t.Errorf("old copy report: %q %d %d", snapshot, copyAt, copySeen)
		}
	})
}
