package sqlstore

import (
	"context"
	"database/sql"
	"testing"
)

// The upgrade lets nobody in: no copy and no page of before becomes a share.
// What was there keeps its author, the owner, and a send of before is still
// known; the same send id of an invited person is another one.
func TestTheUpgradeSharesNothing(t *testing.T) {
	eachEngine(t, "cadenza_share_original_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 69); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine,
			`INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
			VALUES ('c_1', 'ana', 'x', 'person', '{}', '{}', '', 'k_1', 1, 1), ('c_2', 'ana', 'y', 'public', '{}', '{}', '', 'k_1', 1, 1)`,
			`INSERT INTO answer_receipts (owner_id, send_id, thread_id, fingerprint, result, created_at) VALUES ('ana', 'send-1', 't_1', 'f', '[]', 5)`)
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		count := func(query string) (n int) {
			t.Helper()
			if err := d.QueryRowContext(ctx, query).Scan(&n); err != nil {
				t.Fatalf("%s: %v", query, err)
			}
			return n
		}
		for _, table := range []string{"share_people", "share_links", "artifact_takedowns", "trace", "member_marks", "member_usage"} {
			if n := count(`SELECT COUNT(*) FROM ` + table); n != 0 {
				t.Errorf("the upgrade filled %s with %d rows", table, n)
			}
		}
		if n := count(`SELECT COUNT(*) FROM copies WHERE one_person = 0 AND used_by = '' AND used_at = 0 AND token_hash = '' AND address_sealed = ''`); n != 2 {
			t.Errorf("%d of 2 copies are as they were", n)
		}
		if n := count(`SELECT COUNT(*) FROM answer_receipts WHERE author_id = '' AND send_id = 'send-1' AND fingerprint = 'f' AND result = '[]' AND created_at = 5`); n != 1 {
			t.Errorf("%d of 1 receipts are as they were", n)
		}
		insert := `INSERT INTO answer_receipts (owner_id, author_id, send_id, thread_id, fingerprint, result, created_at) VALUES ('ana', ?, 'send-1', 't_1', 'g', '[]', 6)`
		if _, err := d.ExecContext(ctx, rebind(engine, insert), "eve"); err != nil {
			t.Errorf("an invited person's send with the owner's send id: %v", err)
		}
		if _, err := d.ExecContext(ctx, rebind(engine, insert), "eve"); err == nil {
			t.Error("the same send twice is stored twice")
		}
	})
}
