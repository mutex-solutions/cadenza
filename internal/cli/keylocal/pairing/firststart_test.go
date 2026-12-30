//go:build linux || darwin

package pairing

import (
	"bytes"
	"crypto/ed25519"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
)

// Of helpers that start at once in an empty folder, each that starts has the
// key that is kept: one that pairs with another key can't start again.
func TestAHelperThatStartsHasTheKeptKey(t *testing.T) {
	for range 200 {
		dir := folder(t)
		started := make([]*identity, 8)
		var all sync.WaitGroup
		for n := range started {
			all.Go(func() { started[n], _ = load(dir, "dana") })
		}
		all.Wait()
		for _, i := range started {
			if i == nil {
				continue // it said that it did not start
			}
			if kept := start(t, dir).ID(); i.ID() != kept {
				_, err := i.Pair(home)
				_, again := load(dir, "dana")
				t.Fatalf("one runs as %s, but %s is kept; it pairs (%v), and the next start says: %v", i.ID(), kept, err, again)
			}
		}
	}
}

// Two helpers start for the first time in one folder. The second begins to
// write its key while the first is between its write and its place. A helper
// that hears "kept" runs with that key, so it must be the one on disk: else it
// pairs as somebody the next start doesn't know.
func TestAKeyThatIsKeptIsTheOneOnDisk(t *testing.T) {
	dir := folder(t)
	mine := bytes.Repeat([]byte{0xA}, ed25519.SeedSize)
	theirs := bytes.Repeat([]byte{0xB}, ed25519.SeedSize)
	var theirErr error
	err := keep(dir, keylocal.IdentityFile, keylocal.PrivateMode, mine, func(from, to string) error {
		var placed error
		theirErr = keep(dir, keylocal.IdentityFile, keylocal.PrivateMode, theirs, func(theirFrom, theirTo string) error {
			placed = os.Link(from, to) // the first helper's place, with the second at its own
			return os.Link(theirFrom, theirTo)
		})
		return placed
	})
	kept, readErr := os.ReadFile(filepath.Join(dir, keylocal.IdentityFile))
	must(t, readErr)
	if err == nil && !bytes.Equal(kept, mine) {
		t.Error("the first helper hears that its key is kept, but the second one's key is on disk")
	}
	if theirErr == nil && !bytes.Equal(kept, theirs) {
		t.Error("the second helper hears that its key is kept, but the first one's key is on disk")
	}
	if err == nil && theirErr == nil {
		t.Error("both hear that their key is kept")
	}
}
