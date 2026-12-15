package postgres

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
)

// Load order works for names that regclass would quote (review of #42).
func TestLoadOrderWithQuotedNames(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `CREATE TABLE "Zparent" (id int PRIMARY KEY); CREATE TABLE "Achild" (p int REFERENCES "Zparent" (id))`); err != nil {
		t.Fatal(err)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // read only
	got, err := loadOrder(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Zparent", "Achild"}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}
