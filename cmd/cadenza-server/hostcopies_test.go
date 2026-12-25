package main

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
)

// Before a restore an operator gives the backup's file and gets what the
// other servers keep; the server may be running.
func TestHostCopiesCommand(t *testing.T) {
	dir, archive := t.TempDir(), filepath.Join(t.TempDir(), "before.tar.gz")
	t.Setenv("CADENZA_DATA_DIR", dir)
	for want, args := range map[string][]string{"usage": {"host-copies"}, "a time such as": {"host-copies", "yesterday"}, "no server's data here": {"host-copies", "2026-12-26T08:00:00Z"}} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%v: %v, want %q", args, err, want)
		}
	}
	db := openServer(t)
	printed(t, "backup", archive)
	if _, err := db.Exec(`INSERT INTO sent_copies (id, owner_id, artifact_id, title, audience, host_id, remote_id, copy_id, link,
		to_person, recipient_id, version, sync, sent_by, created_at, updated_at)
		VALUES ('sc_1', 'o', 't_1', 'Secret title', 'public', 'h_1', 'c_1', '', 'https://team.test/p/x', '', '', 1, 'off', '', 4102444800000, 4102444800000)`); err != nil {
		t.Fatal(err)
	}
	for _, since := range []string{archive, "2026-12-26T08:00:00Z"} {
		out := printed(t, "host-copies", since)
		list, _ := out["copies"].([]any)
		if len(list) != 1 || out["since"] == "" {
			t.Fatalf("since %s: %v", since, out)
		}
		c := list[0].(map[string]any)
		if c["change"] != "made" || c["link"] != "https://team.test/p/x" || c["title"] != nil {
			t.Errorf("listed %v", c)
		}
	}
	if list, _ := printed(t, "host-copies", "2101-01-01T00:00:00Z")["copies"].([]any); list == nil || len(list) != 0 {
		t.Errorf("nothing since: %v", list)
	}
}

// openServer starts a server on the test's settings, as one that runs beside
// the command, and returns its database.
func openServer(t *testing.T) *sql.DB {
	t.Helper()
	cfg, err := app.LoadConfig(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(context.Background(), cfg, "test", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	db, err := sql.Open("sqlite", strings.TrimPrefix(cfg.Database, "sqlite:"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
