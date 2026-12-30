//go:build linux || darwin

package pairing

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// line is a pairing as it stands in its file.
func line(t testing.TB, s keywire.Signed) []byte {
	t.Helper()
	b, err := json.Marshal(keywire.Post{Statement: string(s.Body), Sig: keywire.Base64(s.Sig)})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Only what a helper signed passes, whatever else is in the file.
func FuzzParsePairing(f *testing.F) {
	dir := f.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // a folder
		f.Fatal(err)
	}
	i, err := load(dir, "dana")
	if err != nil {
		f.Fatal(err)
	}
	s, err := i.Pair(home)
	if err != nil {
		f.Fatal(err)
	}
	good := line(f, s)
	f.Add(good)
	f.Add(good[:len(good)-1])
	f.Add([]byte(`{"statement":"{}","sig":""}`))
	f.Add([]byte(`null`))
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := parsePairing(b)
		if err != nil {
			return
		}
		var kept keywire.Post
		if json.Unmarshal(b, &kept) != nil || string(keywire.EncodePair(p)) != kept.Statement {
			t.Errorf("%q passes for %+v", b, p)
		}
		sig, err := keywire.FromBase64(kept.Sig)
		if err != nil || keywire.Verify(p.Public, keywire.PrefixPair, keywire.Signed{Body: []byte(kept.Statement), Sig: sig}) != nil {
			t.Errorf("%q passes unsigned", b)
		}
	})
}
