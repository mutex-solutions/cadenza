package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
)

func TestHelpForSavedLinks(t *testing.T) {
	if !strings.Contains(keyHelp, "showing saved links (links still open)") ||
		keyEffects["address_key"] != "Saved links can no longer be shown. Existing links still open." {
		t.Error("keys help must explain that saved links still open")
	}
	if !strings.Contains(openLinksHelp, "switched off, expired, or reset") {
		t.Error("open-links help must mention reset links")
	}
}

func keyStart(t *testing.T) error {
	t.Helper()
	cfg, err := app.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	s, err := app.New(context.Background(), cfg, "test", slog.New(slog.DiscardHandler))
	if err == nil {
		s.Close()
	}
	return err
}

func keyDB(t *testing.T, dir string) *sql.DB {
	t.Helper()
	t.Setenv("CADENZA_DATA_DIR", dir)
	t.Setenv("CADENZA_DATABASE", "")
	t.Setenv("CADENZA_AUTO_SECRET_KEY", "")
	t.Setenv("CADENZA_SECRET_KEY", "")
	t.Setenv("CADENZA_SECRET_KEY_FILE", "")
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "cadenza.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestKeyUpgrade(t *testing.T) {
	db := keyDB(t, t.TempDir())
	execute(t, db, `INSERT INTO share_hosts(id,owner_id,name,url,host_key,agents_may_publish,publishes,created_at) VALUES ('h','o','','','host',0,0,1)`)
	execute(t, db, `INSERT INTO signin_settings(id,data,updated_at) VALUES (1,'{}',1) ON CONFLICT(id) DO UPDATE SET data='{}'`)
	t.Setenv("CADENZA_SECRET_KEY", strings.Repeat("a", 32))
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{`SELECT count(*) FROM settings WHERE key IN ('file_signing_seed','address_key','blob_signing_secret','vapid_private','relay_key','handle_hash_key') AND value NOT LIKE 'v1.%'`, `SELECT count(*) FROM share_hosts WHERE host_key NOT LIKE 'v1.%'`, `SELECT count(*) FROM signin_settings WHERE data NOT LIKE 'v1.%'`} {
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%d values not wrapped", n)
		}
	}
	for _, key := range []string{"", strings.Repeat("b", 32), "short"} {
		t.Setenv("CADENZA_SECRET_KEY", key)
		if err := keyStart(t); err == nil || !strings.Contains(err.Error(), "CADENZA_SECRET_KEY") {
			t.Errorf("expected key error, got %v", err)
		}
	}
}

func TestKeyCommands(t *testing.T) {
	db := keyDB(t, t.TempDir())
	next := filepath.Join(t.TempDir(), "new")
	if err := os.WriteFile(next, []byte(strings.Repeat("a", 64)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"keys", "rewrap", next}); err != nil {
		t.Error(err)
	}
	t.Setenv("CADENZA_SECRET_KEY_FILE", next)
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"address_key", "blob_signing_secret", "relay_key", "file_signing_seed", "vapid_private", "handle_hash_key"} {
		read := func() string {
			var s string
			_ = db.QueryRow(`SELECT value FROM settings WHERE key=?`, k).Scan(&s)
			return s
		}
		old := read()
		if err := run([]string{"keys", "renew", k}); err != nil {
			t.Error(err)
			continue
		}
		if now := read(); now == old || !strings.HasPrefix(now, "v1.") {
			t.Errorf("%s not renewed", k)
		}
	}
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
}

func TestKeyBackup(t *testing.T) {
	keyDB(t, t.TempDir())
	t.Setenv("CADENZA_SECRET_KEY", strings.Repeat("a", 32))
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "backup.tar.gz")
	out := printed(t, "backup", file)
	if out["secrets_wrapped"] != true || out["key_fingerprint"] == nil {
		t.Error("missing backup fingerprint")
	}
	t.Setenv("CADENZA_SECRET_KEY", "")
	t.Setenv("CADENZA_DATA_DIR", t.TempDir())
	if err := run([]string{"restore", file}); err == nil || !strings.Contains(err.Error(), "CADENZA_SECRET_KEY") {
		t.Errorf("restore without a key: %v", err)
		return
	}
	t.Setenv("CADENZA_SECRET_KEY", strings.Repeat("b", 32))
	if err := run([]string{"restore", file, "--force"}); err == nil {
		t.Fatal("restored with wrong key")
	}
	t.Setenv("CADENZA_SECRET_KEY", strings.Repeat("a", 32))
	printed(t, "restore", file)
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
}

func TestKeyAutomatic(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CADENZA_DATA_DIR", dir)
	t.Setenv("CADENZA_AUTO_SECRET_KEY", "1")
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "secret.key")
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0077 != 0 {
		t.Error("key file is not private")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := keyStart(t); err == nil {
		t.Fatal("started after key was lost")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("replaced lost key")
	}
}

// The backups of a server that already runs would need a file its owner doesn't
// know of.
func TestKeyAutomaticNotForAnExistingServer(t *testing.T) {
	dir := t.TempDir()
	keyDB(t, dir)
	t.Setenv("CADENZA_AUTO_SECRET_KEY", "1")
	for range 2 {
		if err := keyStart(t); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "secret.key")); !os.IsNotExist(err) {
		t.Error("made a key for a server that already had data")
	}
}

func TestKeyConnectionCodes(t *testing.T) {
	db := keyDB(t, t.TempDir())
	execute(t, db, `INSERT INTO device_requests(id,code,secret_hash,name,status,created_at,expires_at) VALUES ('d','123456','hash','','pending',1,2)`)
	execute(t, db, `INSERT INTO pairings(id,code,secret_hash,hostname,status,owner_id,machine_id,machine_name,created_at,expires_at) VALUES ('p','123456','hash','','pending','','','',1,2)`)
	t.Setenv("CADENZA_SECRET_KEY", strings.Repeat("a", 32))
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`SELECT code FROM device_requests`, `SELECT code FROM pairings`} {
		var code string
		if err := db.QueryRow(q).Scan(&code); err != nil {
			t.Fatal(err)
		}
		if code == "123456" {
			t.Error("connection code not wrapped")
		}
	}
}

func TestKeyInterruptedExchange(t *testing.T) {
	db := keyDB(t, t.TempDir())
	key := strings.Repeat("a", 32)
	t.Setenv("CADENZA_SECRET_KEY", key)
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
	execute(t, db, `CREATE TRIGGER interrupt_key BEFORE UPDATE ON settings WHEN NEW.key='secret_key_fingerprint' BEGIN SELECT RAISE(ABORT,'interrupted'); END`)
	next := filepath.Join(t.TempDir(), "next")
	if err := os.WriteFile(next, []byte(strings.Repeat("b", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"keys", "rewrap", next}); err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("expected interruption, got %v", err)
	}
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
	execute(t, db, `DROP TRIGGER interrupt_key`)
	if err := run([]string{"keys", "rewrap", next}); err != nil {
		t.Fatal(err)
	}
	if err := keyStart(t); err == nil {
		t.Error("old key accepted")
	}
	t.Setenv("CADENZA_SECRET_KEY", "")
	t.Setenv("CADENZA_SECRET_KEY_FILE", next)
	if err := keyStart(t); err != nil {
		t.Fatal(err)
	}
}

// A backup names the file of the key it needs, or the setting that holds it.
func TestBackupSaysWhereTheKeyIs(t *testing.T) {
	dir := t.TempDir()
	backupSays := func(want string) {
		t.Helper()
		if err := keyStart(t); err != nil {
			t.Fatal(err)
		}
		said, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
		if err != nil {
			t.Fatal(err)
		}
		stderr := os.Stderr
		os.Stderr = said
		printed(t, "backup", filepath.Join(t.TempDir(), "backup.tar.gz"))
		os.Stderr = stderr
		text, err := os.ReadFile(said.Name())
		if err = errors.Join(err, said.Close()); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(text), "can't be restored without the server key, which is not in it: "+want+"\n") {
			t.Errorf("the backup says %q, want the place %s", text, want)
		}
	}
	t.Setenv("CADENZA_DATA_DIR", dir)
	t.Setenv("CADENZA_AUTO_SECRET_KEY", "1")
	backupSays(filepath.Join(dir, "secret.key"))
	key, err := os.ReadFile(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CADENZA_SECRET_KEY", strings.TrimSpace(string(key)))
	backupSays("CADENZA_SECRET_KEY")
}
