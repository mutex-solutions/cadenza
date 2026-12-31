package pairing

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// errOlder is a pairing that an older version of cadenza made. No server and no
// device reads it any more, but the identity it is for stays: it pairs anew.
var errOlder = errors.New("paired under an older version")

// Older reports whether the identity in dir was paired under an older version, and
// not again since.
func Older(dir string) bool {
	_, err := readPairing(dir)
	return errors.Is(err, errOlder)
}

// ofOlder is errOlder for a pairing of an older version that is about this key and
// this user, and another error for any other.
func (i *identity) ofOlder() error {
	b, err := read(i.dir, keylocal.PairingFile, keylocal.PublicMode)
	if err != nil {
		return err
	}
	said, _ := older(b)
	if public, err := keywire.FromBase64(said.Public); err != nil || !ed25519.PublicKey(public).Equal(i.public) {
		return damaged(filepath.Join(i.dir, keylocal.PairingFile))
	}
	if said.User != i.user {
		return fmt.Errorf("%s: paired for another user", i.dir)
	}
	return errOlder
}

type olderPair struct {
	V            int
	Op           string
	User, Public string
}

func older(b []byte) (olderPair, bool) {
	var kept keywire.Post
	var said olderPair
	if json.Unmarshal(b, &kept) != nil || json.Unmarshal([]byte(kept.Statement), &said) != nil {
		return said, false
	}
	return said, said.Op == "pair" && said.V > 0 && said.V < keywire.Version
}
