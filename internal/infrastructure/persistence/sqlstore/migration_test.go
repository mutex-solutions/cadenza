package sqlstore

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // the Postgres driver, for the Postgres case
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A database migrated by a newer release is refused instead of being run
// with a schema this binary does not know.
func TestMigrateRefusesNewerSchema(t *testing.T) {
	eachEngine(t, "cadenza_newer_schema_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := MigrateTo(ctx, d, engine, 2); err != nil {
			t.Fatal(err)
		}
		latest, err := LatestVersion(engine)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, rebind(engine, `INSERT INTO schema_migrations (version) VALUES (?)`), latest+1); err != nil {
			t.Fatal(err)
		}
		err = Migrate(ctx, d, engine)
		if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "newer") {
			t.Fatalf("a newer schema must be refused, got %v", err)
		}
	})
}

// An upgrade never guesses the language of existing work.
func TestPostLanguageMigration(t *testing.T) {
	eachEngine(t, "cadenza_lang_migration_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := t.Context()
		if err := MigrateTo(ctx, d, engine, 71); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO posts (id,owner_id,thread_id,seq,title,summary,summary_html,session_id,retry_id,created_at)
 VALUES ('p_1','o_1','t_1',1,'Xin chào','','','s_1','r1',1)`); err != nil {
			t.Fatal(err)
		}
		if err := MigrateTo(ctx, d, engine, 72); err != nil {
			t.Fatal(err)
		}
		var lang string
		if err := d.QueryRowContext(ctx, `SELECT lang FROM posts WHERE id='p_1'`).Scan(&lang); err != nil {
			t.Fatal(err)
		}
		if lang != "" {
			t.Fatalf("old work got language %q", lang)
		}
	})
}

// Migration 3 fills the counts of threads that existed before it, on both
// engines: each starts from a database at version 2 with rows in it.
func TestThreadCountsMigrationBackfills(t *testing.T) {
	eachEngine(t, "cadenza_migration_test", testCountsBackfill)
}

// Migration 20 moves existing account emails to pending: an address that was
// never verified under v0.2's unreleased accounts must not stay routable.
func TestEmailVerificationMigrationMovesEmailsToPending(t *testing.T) {
	eachEngine(t, "cadenza_email_migration_test", testEmailVerificationMigration)
}

func testEmailVerificationMigration(t *testing.T, d *sql.DB, engine string) {
	ctx := context.Background()
	if err := MigrateTo(ctx, d, engine, 16); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO accounts (id, email, name, role, created_at) VALUES ('o_old', 'old@example.com', 'Old', 'member', 0)`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, d, engine); err != nil {
		t.Fatal(err)
	}
	var email, pending string
	if err := d.QueryRowContext(ctx, rebind(engine, `SELECT email, pending_email FROM accounts WHERE id = ?`), "o_old").Scan(&email, &pending); err != nil {
		t.Fatal(err)
	}
	if email != "" || pending != "old@example.com" {
		t.Fatalf("old account after migration: email %q, pending %q", email, pending)
	}
}

// eachEngine runs fn on an empty in-memory SQLite database, and on Postgres
// in its own schema when CADENZA_TEST_POSTGRES is set.
func eachEngine(t *testing.T, schema string, fn func(t *testing.T, d *sql.DB, engine string)) {
	t.Helper()
	t.Run("sqlite", func(t *testing.T) {
		d, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		d.SetMaxOpenConns(1)
		defer d.Close()
		fn(t, d, "sqlite")
	})
	t.Run("postgres", func(t *testing.T) {
		url := os.Getenv("CADENZA_TEST_POSTGRES")
		if url == "" {
			t.Skip("CADENZA_TEST_POSTGRES not set")
		}
		// A schema of its own: the store suites of the other packages use
		// public in the same database, at the same time.
		admin, err := sql.Open("pgx", url)
		if err != nil {
			t.Fatal(err)
		}
		defer admin.Close()
		if _, err := admin.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE; CREATE SCHEMA ` + schema); err != nil {
			t.Fatal(err)
		}
		sep := "?"
		if strings.Contains(url, "?") {
			sep = "&"
		}
		d, err := sql.Open("pgx", url+sep+"search_path="+schema)
		if err != nil {
			t.Fatal(err)
		}
		d.SetMaxOpenConns(1)
		defer d.Close()
		fn(t, d, "postgres")
	})
}

func testCountsBackfill(t *testing.T, d *sql.DB, engine string) {
	ctx := context.Background()
	if err := MigrateTo(ctx, d, engine, 2); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at)
		 VALUES ('t_1', 'o', 's', 'm', 'a', 'open', 3, 0, 0), ('t_2', 'o', 's', 'm', 'b', 'open', 1, 0, 0)`,
		`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at)
		 VALUES ('p_1', 'o', 't_1', 1, '', '', '', 's', 'r1', 0), ('p_2', 'o', 't_1', 2, '', '', '', 's', 'r2', 0)`,
		`INSERT INTO questions (id, owner_id, thread_id, post_id, session_id, text, text_html, choices, waiting, notify_title,
		   status, replaced_by, retry_id, created_at)
		 VALUES ('q_1', 'o', 't_1', '', 's', '', '', '', false, '', 'open', '', 'r1', 0),
		        ('q_2', 'o', 't_1', '', 's', '', '', '', false, '', 'answered', '', 'r2', 0)`,
	} {
		if _, err := d.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(ctx, d, engine); err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int{"t_1": {2, 1}, "t_2": {0, 0}}
	for id, w := range want {
		var posts, open int
		err := d.QueryRowContext(ctx, rebind(engine, `SELECT post_count, open_questions FROM threads WHERE id = ?`), id).Scan(&posts, &open)
		if err != nil {
			t.Fatal(err)
		}
		if posts != w[0] || open != w[1] {
			t.Errorf("%s: %d posts, %d open questions; want %d, %d", id, posts, open, w[0], w[1])
		}
	}
}
