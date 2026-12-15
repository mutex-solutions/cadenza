package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTestArchive writes a backup whose files folder holds files, with a
// manifest that matches whatever it holds.
func writeTestArchive(t *testing.T, files map[string]string) string {
	t.Helper()
	work, blobs := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(work, sqliteName), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		p := filepath.Join(blobs, "sha256", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{Format: Format, Engine: "sqlite"}
	if err := writeArchive(f, work, blobs, &m); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return out
}

// sha256 of "hello".
const helloSum = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"

// A file whose bytes do not match its name is refused even when the
// manifest was rewritten to match (review of #42, M2).
func TestRestoreChecksFileNames(t *testing.T) {
	good := writeTestArchive(t, map[string]string{helloSum[:2] + "/" + helloSum[2:]: "hello"})
	if _, err := extract(good, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for name, files := range map[string]map[string]string{
		"swapped bytes": {helloSum[:2] + "/" + helloSum[2:]: "evil"},
		"wrong folder":  {"ff/" + helloSum[2:]: "hello"},
		"flat name":     {helloSum: "hello"},
	} {
		_, err := extract(writeTestArchive(t, files), t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "does not hold the file its name says") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
