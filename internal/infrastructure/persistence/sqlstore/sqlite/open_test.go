package sqlite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDamagedDatabaseNamesTheFileAndHowToRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "home.db")
	if err := os.WriteFile(path, []byte(strings.Repeat("damaged", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := Open(t.Context(), path)
	if err == nil {
		st.Close()
		t.Fatal("opened a damaged database")
	}
	for _, want := range []string{path, "cadenza-server restore BACKUP --force"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q: %v", want, err)
		}
	}
}
