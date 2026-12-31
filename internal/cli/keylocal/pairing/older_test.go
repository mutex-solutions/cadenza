//go:build linux || darwin

package pairing

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// makeOlder turns the pairing in dir into one of another version.
func makeOlder(t *testing.T, dir, version string) {
	t.Helper()
	path := filepath.Join(dir, keylocal.PairingFile)
	b, err := os.ReadFile(path)
	must(t, err)
	var kept keywire.Post
	must(t, json.Unmarshal(b, &kept))
	kept.Statement = strings.Replace(kept.Statement, `"v":3`, `"v":`+version, 1)
	b, err = json.Marshal(kept)
	must(t, err)
	must(t, os.WriteFile(path, b, 0o600))
}

// The identity of a computer that was paired under an older version stays, and
// pairs anew with the same key.
func TestAnOlderPairingIsMadeAnew(t *testing.T) {
	dir := folder(t)
	first := paired(t, dir)
	makeOlder(t, dir, "2")
	i := start(t, dir)
	if !Older(dir) || i.Paired() || i.ID() != first.ID() {
		t.Fatalf("older %t, paired %t", Older(dir), i.Paired())
	}
	if _, _, err := Words(dir); !errors.Is(err, errOlder) {
		t.Errorf("its words: %v", err)
	}
	s, err := i.Pair(home)
	must(t, err)
	if p, err := keywire.ParsePair(s.Body); err != nil || !p.Public.Equal(first.Public()) || Older(dir) || i.Context() != home {
		t.Errorf("paired as %+v, %v", p, err)
	}
	if again := start(t, dir); again.Context() != home {
		t.Error("the new pairing wasn't kept")
	}
}

// Only a pairing of this key and this user counts as an older one, and one of a
// newer version doesn't.
func TestWhatIsNoOlderPairing(t *testing.T) {
	other := folder(t)
	paired(t, other)
	makeOlder(t, other, "2")
	b, err := os.ReadFile(filepath.Join(other, keylocal.PairingFile))
	must(t, err)
	dir := folder(t)
	paired(t, dir)
	must(t, os.WriteFile(filepath.Join(dir, keylocal.PairingFile), b, 0o600)) //nolint:gosec // as above
	if _, err := Load(dir, "dana"); err == nil {
		t.Error("another key's pairing was taken")
	}
	if _, err := Load(other, "somebody"); err == nil {
		t.Error("another user's pairing was taken")
	}
	newer := folder(t)
	paired(t, newer)
	makeOlder(t, newer, "4")
	if _, err := Load(newer, "dana"); err == nil || errors.Is(err, fs.ErrNotExist) || Older(newer) {
		t.Errorf("a newer one: %v", err)
	}
}
