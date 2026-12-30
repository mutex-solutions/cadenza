package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A questions file that can't be read is not a file with a mistake in it.
func TestAskNamesAFileItCannotRead(t *testing.T) {
	f := newFakeAPI(t)
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`[{"text":"Go?",}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	// What the system says of it: a run's folder isn't there either.
	_, err := os.ReadFile(filepath.Join(t.TempDir(), "work", "missing.json"))
	gone, ok := errors.AsType[*fs.PathError](err)
	if !ok {
		t.Fatal(err)
	}
	for ask, want := range map[string]string{"@missing.json": "missing.json: " + gone.Err.Error(), "@" + bad: "--ask is not valid JSON", "[{": "--ask is not valid JSON"} {
		r := f.run("", "post", "--title", "T", "--template", "note", "--data", goodNote, "--ask", ask)
		s := r.errOut.String()
		if r.code != spec.ExitError || !strings.Contains(s, want) || !strings.Contains(s, "reading --ask") == strings.HasPrefix(ask, "@missing") || !strings.Contains(s, `"fix"`) {
			t.Errorf("%s: exit %d %s", ask, r.code, s)
		}
	}
}
