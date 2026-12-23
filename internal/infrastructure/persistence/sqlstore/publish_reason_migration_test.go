package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// Publish requests made before agents could say why have an empty reason, on
// both engines, and stay as they were.
func TestPublishRequestsBeforeReasons(t *testing.T) {
	eachEngine(t, "cadenza_publish_reason_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 33); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO publish_requests (id, owner_id, session_id, machine_id, agent, artifact_id, dest, host_id, to_person,
			sync, status, created_at, decided_at) VALUES ('pr_old', 'o', 's', 'm', 'codex', 't_1', 'person', '', '@bao', 0, 'open', 1, 0)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		var status, reason string
		if err := d.QueryRowContext(ctx, `SELECT status, reason FROM publish_requests WHERE id = 'pr_old'`).Scan(&status, &reason); err != nil {
			t.Fatal(err)
		}
		if status != "open" || reason != "" {
			t.Fatalf("an old request is %q with reason %q", status, reason)
		}
	})
}
