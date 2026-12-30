package sqlstore

import (
	"database/sql"
	"testing"
)

func TestOldReportsKeepTheirAddressWithoutGuessingAnOwner(t *testing.T) {
	eachEngine(t, "cadenza_report_owner_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := t.Context()
		if err := MigrateTo(ctx, d, engine, 81); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO reports (id,reason,path,name,email,details,status,created_at) VALUES ('rp_old','other','/s/old','Ana','ana@example.org','old','received',1)`)
		if err := MigrateTo(ctx, d, engine, 91); err != nil {
			t.Fatal(err)
		}
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		var path string
		if err := d.QueryRowContext(ctx, `SELECT path FROM reports WHERE id='rp_old' AND page_owner IS NULL`).Scan(&path); err != nil || path != "/s/old" {
			t.Fatalf("old report: %q, %v", path, err)
		}
	})
}
