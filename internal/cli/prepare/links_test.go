package prepare

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A link is judged by the file it leads to: its own name says nothing about
// what would be uploaded.
func TestALinkToASecretsFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	for _, name := range []string{".env", "notes.log"} {
		if err := os.WriteFile(at(name), []byte("A=1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{"report.log": ".env", "again.log": "report.log", "plain.log": "notes.log"} {
		if err := os.Symlink(at(to), at(link)); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	for _, name := range []string{"report.log", "again.log"} {
		_, err := File(context.Background(), at(name), Options{})
		if e := wantInvalid(t, err); !strings.Contains(e.Msg, "looks like a secrets file") {
			t.Errorf("%s: %v", name, e)
		}
	}
	p, err := File(context.Background(), at("plain.log"), Options{})
	if err != nil || p.File.Name != "plain.log" {
		t.Errorf("a link to an ordinary file: %+v %v", p, err)
	}
}
