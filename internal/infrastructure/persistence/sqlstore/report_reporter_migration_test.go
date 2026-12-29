package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Reports from before the reporter was kept stay as they were and name none,
// on both engines.
func TestReportsBeforeTheirReporterWasKept(t *testing.T) {
	eachEngine(t, "cadenza_report_reporter_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 80); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO account_reports (id, kind, account_id, target_ref, title, reason, reporter, snapshot, status, handled_by, note, created_at)
			VALUES ('rp_copy', 'copy', 'o', 'c', 't', 'r', 'bao', 'Plan', 'open', '', '', 1)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		var reason, reporter, status, by string
		if err := d.QueryRowContext(ctx, `SELECT reason, reporter, status, reporter_id FROM account_reports`).Scan(&reason, &reporter, &status, &by); err != nil {
			t.Fatal(err)
		}
		if reason != "r" || reporter != "bao" || status != "open" || by != "" {
			t.Errorf("old report: %q %q %q %q", reason, reporter, status, by)
		}
	})
}
