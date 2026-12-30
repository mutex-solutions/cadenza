package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
)

// A forced restore tried twice keeps both safety copies: the first stays in
// cadenza_before_restore, the second in cadenza_before_restore_1.
func TestForcedRestoreKeepsNumberedSchemas(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Settings().SetSetting(ctx, "kept", "first"); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := emptyDatabase(ctx, conn, true); err != nil {
		t.Fatal(err)
	}
	if err := unmark(ctx, conn); err != nil { // the first restore finished
		t.Fatal(err)
	}
	// Restore the schema to simulate a second forced restore later.
	st, err = Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Settings().SetSetting(ctx, "kept", "second"); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := emptyDatabase(ctx, conn, true); err != nil {
		t.Fatal(err)
	}
	for schema, want := range map[string]string{BeforeRestoreSchema: "first", BeforeRestoreSchema + "_1": "second"} {
		var got string
		q := `SELECT value FROM ` + pgx.Identifier{schema}.Sanitize() + `.settings WHERE key = 'kept'`
		if err := conn.QueryRow(ctx, q).Scan(&got); err != nil {
			t.Fatalf("%s: %v", schema, err)
		}
		if got != want {
			t.Fatalf("%s kept %q, want %q", schema, got, want)
		}
	}
}
