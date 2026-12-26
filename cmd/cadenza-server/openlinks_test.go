package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
)

func TestOpenLinksRefusesOtherWords(t *testing.T) {
	t.Setenv("CADENZA_DATA_DIR", t.TempDir())
	for _, args := range [][]string{{"open-links"}, {"open-links", "save"}, {"open-links", "list", "x"}, {"open-links", "check", "x", "--older"}} {
		if err := run(args); err == nil || !strings.Contains(err.Error(), "usage: cadenza-server open-links") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// The steps of going back, with the commands an operator types.
func TestOpenLinksCommand(t *testing.T) {
	dir, files := t.TempDir(), t.TempDir()
	t.Setenv("CADENZA_DATA_DIR", dir)
	archive, saved := filepath.Join(files, "before.tar.gz"), filepath.Join(files, "open.json")
	cfg, err := app.LoadConfig(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(context.Background(), cfg, "test", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	db, err := sql.Open("sqlite", strings.TrimPrefix(cfg.Database, "sqlite:"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string) { execute(t, db, q) }
	exec(`INSERT INTO accounts (id, email, name, role, created_at) SELECT 'o', '', '', 'owner', 1 WHERE NOT EXISTS (SELECT 1 FROM accounts)`)
	exec(`INSERT INTO copies (id, owner_id, slug, audience, content, origin, sent_by, key_id, created_at, updated_at)
		VALUES ('c', 'o', 'page', 'public', '{}', '{}', '', '', 1, 1)`)
	printed(t, "backup", archive)
	exec(`UPDATE copies SET removed_at = 2`)
	if out := printed(t, "open-links", "save", saved); out["open_links"] != float64(0) || out["active_accounts"] != float64(1) {
		t.Fatalf("saved %v", out)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if out := printed(t, "restore", archive, "--force"); !strings.Contains(fmt.Sprint(out["before_you_start_the_server"]), "open-links") {
		t.Errorf("restore doesn't say what is open again: %v", out)
	} else if out["replaced_database_kept_as"] != cfg.Database+".before-restore" {
		t.Errorf("restore doesn't say where the later version's database is: %v", out)
	}
	for _, cmd := range []string{"check", "close"} {
		links, _ := printed(t, "open-links", cmd, saved)["links"].([]any)
		if len(links) != 1 || links[0].(map[string]any)["path"] != "/p/page" {
			t.Fatalf("%s lists %v", cmd, links)
		}
	}
	if links, _ := printed(t, "open-links", "check", saved)["links"].([]any); len(links) != 0 {
		t.Fatalf("still open: %v", links)
	}
}

func execute(t *testing.T, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.Exec(q); err != nil {
		t.Fatal(err)
	}
}
