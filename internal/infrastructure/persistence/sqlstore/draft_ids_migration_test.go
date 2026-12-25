package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
)

// Drafts keep every field when their key becomes owner and id, on both
// engines; a canvas still has one draft.
func TestDraftsBeforeTheirKeyNamedTheOwner(t *testing.T) {
	eachEngine(t, "cadenza_draft_ids_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 63); err != nil {
			t.Fatal(err)
		}
		insert := func(id, owner, canvas string) error {
			_, err := d.ExecContext(ctx, fmt.Sprintf(`INSERT INTO drafts (id, owner_id, artifact_id, title, body, files, created_at, updated_at,
				revision, client_id, client_name, base_version, live, kept_revision, only_owner)
				VALUES ('%s', '%s', '%s', 'Plan', 'text', '[]', 1, 2, 3, 'sd_1', 'Pixel 9', 4, TRUE, 5, TRUE)`, id, owner, canvas))
			return err
		}
		if err := insert("d_1", "o_a", "t_1"); err != nil {
			t.Fatal(err)
		}
		if err := insert("d_1", "o_b", ""); !IsUniqueViolation(err) {
			t.Fatalf("before the upgrade an id is one account's: %v", err)
		}
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		var got string
		if err := d.QueryRowContext(ctx, `SELECT id || ' ' || owner_id || ' ' || artifact_id || ' ' || title || ' ' || body || ' ' || files
			|| ' ' || created_at || ' ' || updated_at || ' ' || revision || ' ' || client_id || ' ' || client_name || ' ' || base_version
			|| ' ' || kept_revision FROM drafts WHERE live AND only_owner`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if want := "d_1 o_a t_1 Plan text [] 1 2 3 sd_1 Pixel 9 4 5"; got != want {
			t.Fatalf("the draft is %q, want %q", got, want)
		}
		if err := insert("d_1", "o_b", ""); err != nil {
			t.Fatalf("another account's draft with the same id: %v", err)
		}
		if err := insert("d_1", "o_a", ""); !IsUniqueViolation(err) {
			t.Fatalf("the same account's: %v", err)
		}
		if err := insert("d_2", "o_a", "t_1"); !IsUniqueViolation(err) {
			t.Fatalf("a second draft of a canvas: %v", err)
		}
		index := `SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name IN ('drafts_owner', 'drafts_artifact')`
		if engine == "postgres" {
			index = `SELECT COUNT(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname IN ('drafts_owner', 'drafts_artifact')`
		}
		var n int
		if err := d.QueryRowContext(ctx, index).Scan(&n); err != nil || n != 2 {
			t.Fatalf("%d of the 2 indexes are left: %v", n, err)
		}
	})
}
