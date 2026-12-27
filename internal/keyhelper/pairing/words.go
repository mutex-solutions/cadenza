package pairing

import (
	"encoding/json"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Words gives the eight words a person compares with their phone or browser,
// and the user they are for. It reads only the pairing, which every account
// may read, so it needs no administrator. fs.ErrNotExist before the helper is
// paired.
func Words(dir string) (user string, words [8]string, err error) {
	p, err := readPairing(dir)
	if err != nil {
		return "", words, err
	}
	return p.User, keywire.Words(p), nil
}

// readPairing gives the statement the helper was paired with. It is a signed
// one, so a file that was changed or cut off doesn't pass.
func readPairing(dir string) (keywire.Pair, error) {
	b, err := read(dir, keyhelper.PairingFile, keyhelper.PublicMode)
	if err != nil {
		return keywire.Pair{}, err
	}
	p, err := parsePairing(b)
	if err != nil {
		return keywire.Pair{}, damaged(filepath.Join(dir, keyhelper.PairingFile))
	}
	return p, nil
}

func parsePairing(b []byte) (keywire.Pair, error) {
	var kept keywire.Post
	if json.Unmarshal(b, &kept) != nil {
		return keywire.Pair{}, keywire.ErrMalformed
	}
	p, err := keywire.ParsePair([]byte(kept.Statement))
	if err != nil {
		return keywire.Pair{}, err
	}
	sig, err := keywire.FromBase64(kept.Sig)
	if err != nil {
		return keywire.Pair{}, err
	}
	return p, keywire.Verify(p.Public, keywire.PrefixPair, keywire.Signed{Body: []byte(kept.Statement), Sig: sig})
}
