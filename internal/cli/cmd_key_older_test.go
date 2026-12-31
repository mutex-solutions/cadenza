//go:build linux || darwin

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// A computer that was paired under an older version says so, asks nobody, and
// pairs anew with the same key.
func TestKeyPairsAnewWhatAnOlderVersionPaired(t *testing.T) {
	f, run, dir := newKeyRunner(t)
	found, err := filepath.Glob(filepath.Join(dir, "agents", "*", keylocal.PairingFile))
	if err != nil || len(found) != 1 {
		t.Fatalf("pairings %q, %v", found, err)
	}
	b, err := os.ReadFile(found[0])
	must(t, err)
	var kept w.Post
	must(t, json.Unmarshal(b, &kept))
	kept.Statement = strings.Replace(kept.Statement, `"v":3`, `"v":2`, 1)
	b, err = json.Marshal(kept)
	must(t, err)
	must(t, os.WriteFile(found[0], b, 0o600))
	f.Lock()
	before := w.HelperID(f.pub)
	f.Unlock()
	const says = "paired under an older version of cadenza"
	for _, args := range [][]string{{"status"}, {"use", "TOKEN", "--why", "read", "--", emptyProgram}} {
		if got := run(3, args...); !strings.Contains(got, says) || !strings.Contains(got, "Run cadenza key pair") || strings.Contains(got, "lost") {
			t.Errorf("%s: %q", args[0], got)
		}
	}
	if got := run(0, "pair"); !strings.Contains(got, says) || !strings.Contains(got, "eight words again") || !strings.Contains(got, w.New+" ") {
		t.Errorf("pair: %q", got)
	}
	f.Lock()
	if f.plan.ID != "" || w.HelperID(f.pub) != before {
		t.Error("somebody was asked, or it is another key")
	}
	f.Unlock()
	if got := run(0, "status"); strings.Contains(got, says) {
		t.Errorf("status afterwards: %q", got)
	}
	run(0, "use", "TOKEN", "--why", "read", "--", emptyProgram)
}
