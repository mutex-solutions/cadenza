package main

import (
	"context"
	"database/sql"
	"encoding/json"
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
	exec(`INSERT INTO threads (id,owner_id,session_id,machine_id,title,status,next_seq,created_at,updated_at) VALUES ('a','o','','','','',1,1,1)`)
	exec(`INSERT INTO share_people (artifact_id,owner_id,person_id,role,state,came_by,created_at) VALUES ('a','o','p','edit','in','link',1)`)
	printed(t, "backup", archive)
	exec(`UPDATE share_people SET state='left'`)
	exec(`UPDATE copies SET removed_at = 2`)
	exec(`INSERT INTO invite_stops (email, created_at) VALUES ('stopped@x.test', 2)`)
	checkSavedOpenLinks(t, printed(t, "open-links", "save", saved))
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	out := printed(t, "restore", archive, "--force")
	hint := fmt.Sprint(out["before_you_start_the_server"])
	if !strings.Contains(hint, "open-links") || !strings.Contains(hint, "people") {
		t.Errorf("restore doesn't say what is open again: %v", out)
	} else if out["replaced_database_kept_as"] != cfg.Database+".before-restore" {
		t.Errorf("restore doesn't say where the later version's database is: %v", out)
	}
	for _, cmd := range []string{"check", "close"} {
		result := printed(t, "open-links", cmd, saved)
		if cmd == "close" && result["people_removed"] != float64(1) {
			t.Errorf("missing removal count: %v", result)
		}
		checkStopsListed(t, cmd, result)
		links, _ := result["links"].([]any)
		if len(links) != 1 || links[0].(map[string]any)["path"] != "/p/page" {
			t.Fatalf("%s lists %v", cmd, links)
		}
	}
	if links, _ := printed(t, "open-links", "check", saved)["links"].([]any); len(links) != 0 {
		t.Fatalf("still open: %v", links)
	}
}

func checkStopsListed(t *testing.T, cmd string, result map[string]any) {
	t.Helper()
	stops, note := fmt.Sprint(result["invite_stops"]), fmt.Sprint(result["note"])
	if stops != "map[stopped_again:1]" || cmd == "close" && !strings.Contains(note, `"invite_stops"`) {
		t.Errorf("%s says %s about who stopped invitations: %s", cmd, stops, note)
	}
}

func TestEarlierListDoesNotClaimAccessClosed(t *testing.T) {
	dir := t.TempDir()
	db := keyDB(t, dir)
	execute(t, db, `INSERT INTO accounts (id,email,name,role,created_at) SELECT 'o','','','owner',1 WHERE NOT EXISTS (SELECT 1 FROM accounts)`)
	saved, earlier := filepath.Join(dir, "saved.json"), filepath.Join(dir, "earlier.json")
	printed(t, "open-links", "save", saved)
	data, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	var list map[string]json.RawMessage
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	delete(list, "access")
	data, err = json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(earlier, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out := printed(t, "open-links", "close", earlier)
	if !strings.Contains(fmt.Sprint(out["warning"]), "cannot check sign-ins") || strings.Contains(fmt.Sprint(out["note"]), `"access"`) {
		t.Errorf("misleading earlier-list result: %v", out)
	}
	out = printed(t, "open-links", "close", saved)
	if access, ok := out["access"].(map[string]any); !ok || len(access) != 0 || !strings.Contains(fmt.Sprint(out["note"]), `"access"`) {
		t.Errorf("missing empty access result after checking sign-ins: %v", out)
	}
}

// An empty check says there is nothing left to close, instead of telling the
// admin to run close once more.
func TestOpenLinksCheckSaysNothingLeftToClose(t *testing.T) {
	dir := t.TempDir()
	db := keyDB(t, dir)
	execute(t, db, `INSERT INTO accounts (id,email,name,role,created_at) SELECT 'o','','','owner',1 WHERE NOT EXISTS (SELECT 1 FROM accounts)`)
	saved := filepath.Join(dir, "saved.json")
	printed(t, "open-links", "save", saved)
	out := printed(t, "open-links", "check", saved)
	note := fmt.Sprint(out["note"])
	if !strings.Contains(note, "nothing left to close") || strings.Contains(note, "close these with") {
		t.Errorf("an empty check says what is left to close: %v", out)
	}
}

func TestRestoreInstructionsAgree(t *testing.T) {
	for _, page := range []string{"reference/server-commands.md", "maintainers/hosted-runbook.md", "maintainers/deploying-hosted.md"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "docs", page))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(string(data)), " ")
		if page == "reference/server-commands.md" && !strings.Contains(text, "cadenza:v0.3.26 open-links save") {
			t.Error("Docker save example predates invitation checks")
		}
		terms := []string{"v0.3.26 or later", "`access`"}
		if page != "maintainers/deploying-hosted.md" {
			terms = append(terms, "`access` must be empty", "no warning about an earlier list")
		}
		for _, term := range terms {
			if !strings.Contains(text, term) {
				t.Errorf("%s lacks %q", page, term)
			}
		}
	}
	if !strings.Contains(openLinksHelp, "v0.3.26 or later") || strings.Contains(openLinksHelp, "earlier passwords and removed passkeys") {
		t.Error("help does not distinguish lists that can check invitations")
	}
}

func execute(t *testing.T, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.Exec(q); err != nil {
		t.Fatal(err)
	}
}

func checkSavedOpenLinks(t *testing.T, out map[string]any) {
	t.Helper()
	note := fmt.Sprint(out["note"])
	if !strings.Contains(note, "private") || !strings.Contains(note, "who left") {
		t.Errorf("missing privacy instructions: %s", note)
	}
	for _, term := range []string{"share links", "who left", "accept again"} {
		if !strings.Contains(openLinksHelp, term) {
			t.Errorf("open-links help lacks %q", term)
		}
	}
	if out["open_links"] != float64(0) || out["active_accounts"] != float64(1) {
		t.Fatalf("saved %v", out)
	}
}
