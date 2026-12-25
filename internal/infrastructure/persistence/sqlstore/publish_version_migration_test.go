package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Publish requests made before they kept a version have version 0, on both
// engines, and stay as they were.
func TestPublishRequestsBeforeVersions(t *testing.T) {
	eachEngine(t, "cadenza_publish_version_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 36); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO publish_requests (id, owner_id, session_id, machine_id, agent, artifact_id, dest, host_id, to_person,
			sync, status, created_at, decided_at, reason) VALUES ('pr_old', 'o', 's', 'm', 'codex', 't_1', 'person', '', '@bao', 1, 'open', 1, 0, 'why')`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		var status, reason string
		var sync, version int64
		if err := d.QueryRowContext(ctx, `SELECT status, reason, sync, version FROM publish_requests WHERE id = 'pr_old'`).
			Scan(&status, &reason, &sync, &version); err != nil {
			t.Fatal(err)
		}
		if status != "open" || reason != "why" || sync != 1 || version != 0 {
			t.Fatalf("an old request is %q, reason %q, sync %d, version %d", status, reason, sync, version)
		}
	})
}
