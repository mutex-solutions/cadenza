package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// draw takes its changes as a file and has no --data.
func TestDrawNamesTheFileThatIsNoJSON(t *testing.T) {
	f := newFakeAPI(t)
	file := filepath.Join(t.TempDir(), "mix.json")
	if err := os.WriteFile(file, []byte(`{"set":[{"id":"a1","x":80}]}`+"\n"+`{"remove":["b1"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	r := f.run("", "draw", openID, "2", file)
	msg := r.errOut.String()
	if r.code != spec.ExitError || strings.Contains(msg, "--data") || !strings.Contains(msg, "mix.json") || !strings.Contains(msg, "one JSON object") || !strings.Contains(msg, "cadenza draw ID VERSION changes.json") {
		t.Errorf("exit %d: %s", r.code, msg)
	}
	r = f.run("", "draw", openID, "2", filepath.Join(t.TempDir(), "gone.json"))
	if msg = r.errOut.String(); r.code != spec.ExitError || strings.Contains(msg, "--data") || !strings.Contains(msg, "gone.json") {
		t.Errorf("a missing file: exit %d: %s", r.code, msg)
	}
}
