package pairing

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

type identity struct {
	dir, user, system string
	public            ed25519.PublicKey
	// sign has the private key inside, so that no print of an identity shows it.
	sign func(message []byte) []byte
	now  func() time.Time

	mu      sync.Mutex
	context keywire.Context // empty until it is paired
}

// Load gives the identity kept in dir, the helper's own folder, or makes a new
// one in an empty folder. user is the one whose programs may ask. A pairing
// made for another user is refused: the person compared words that name them.
func Load(dir, user string) (keylocal.Identity, error) {
	i, err := load(dir, user)
	if err != nil {
		return nil, err
	}
	return i, nil
}

func load(dir, user string) (*identity, error) {
	seed, err := read(dir, keylocal.IdentityFile, keylocal.PrivateMode)
	if errors.Is(err, fs.ErrNotExist) {
		seed, err = newSeed(dir)
	}
	if err != nil {
		return nil, err
	}
	if len(seed) != ed25519.SeedSize {
		return nil, damaged(filepath.Join(dir, keylocal.IdentityFile))
	}
	key := ed25519.NewKeyFromSeed(seed)
	clear(seed)
	if err := sweep(dir, keylocal.IdentityFile, keylocal.PairingFile); err != nil {
		return nil, err
	}
	i := &identity{dir: dir, user: user, system: runtime.GOOS, public: key.Public().(ed25519.PublicKey), now: time.Now,
		sign: func(message []byte) []byte { return ed25519.Sign(key, message) }}
	if err := i.readPairing(); err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, errOlder) {
		return nil, err
	}
	return i, nil
}

// newSeed makes and keeps a private key. Files of an identity without its key
// are left from a reset that was cut off, so they don't pass to a new one.
func newSeed(dir string) ([]byte, error) {
	for _, name := range []string{keylocal.PairingFile} {
		_, err := os.Lstat(filepath.Join(dir, name)) //nolint:gosec // the helper's own folder
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s: %s is there without %s", dir, name, keylocal.IdentityFile)
		}
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	return seed, keep(dir, keylocal.IdentityFile, keylocal.PrivateMode, seed, os.Link)
}

// StillHere checks the saved identity without ever creating a replacement.
func StillHere(dir string, id keylocal.Identity) bool {
	seed, err := read(dir, keylocal.IdentityFile, keylocal.PrivateMode)
	defer clear(seed)
	if err != nil || len(seed) != ed25519.SeedSize {
		return false
	}
	key := ed25519.NewKeyFromSeed(seed)
	defer clear(key)
	return id.Public().Equal(key.Public())
}

func (i *identity) ID() string { return keywire.HelperID(i.public) }

func (i *identity) Public() ed25519.PublicKey { return slices.Clone(i.public) }

func (i *identity) Paired() bool { return i.Context() != keywire.Context{} }

func (i *identity) Context() keywire.Context {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.context
}

func (i *identity) Sign(prefix string, body []byte) []byte {
	return i.sign(append([]byte(prefix), body...))
}

func (i *identity) Pair(c keywire.Context) (keywire.Signed, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !keywire.CanonicalHTTPS(c.Server) {
		return keywire.Signed{}, keylocal.ErrNotHTTPS
	}
	if (i.context == keywire.Context{}) {
		if err := i.keepPairing(c); err != nil {
			return keywire.Signed{}, err
		}
	}
	if i.context != c {
		return keywire.Signed{}, keylocal.ErrPaired
	}
	return i.statement(c)
}

// keepPairing ties the helper to c. A pairing that is on disk already stays:
// an earlier try got that far and then failed, so it is read instead. One of an
// older version is replaced.
func (i *identity) keepPairing(c keywire.Context) error {
	s, err := i.statement(c)
	if err != nil {
		return err
	}
	b, err := json.Marshal(keywire.Post{Statement: string(s.Body), Sig: keywire.Base64(s.Sig)})
	if err != nil {
		return err
	}
	place := os.Link
	if Older(i.dir) {
		place = os.Rename
	}
	err = keep(i.dir, keylocal.PairingFile, keylocal.PublicMode, b, place)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return i.readPairing()
}

func (i *identity) statement(c keywire.Context) (keywire.Signed, error) {
	body := keywire.EncodePair(keywire.Pair{Context: c, User: i.user, Helper: i.ID(), OS: i.system, Public: i.public, At: i.now().Unix()})
	if _, err := keywire.ParsePair(body); err != nil { // no server or device would read it
		return keywire.Signed{}, err
	}
	return keywire.Signed{Body: body, Sig: i.Sign(keywire.PrefixPair, body)}, nil
}

func (i *identity) readPairing() error {
	p, err := readPairing(i.dir)
	if errors.Is(err, errOlder) {
		return i.ofOlder()
	}
	if err != nil {
		return err
	}
	if !p.Public.Equal(i.public) || !keywire.CanonicalHTTPS(p.Server) {
		return damaged(filepath.Join(i.dir, keylocal.PairingFile))
	}
	if p.User != i.user {
		return fmt.Errorf("%s: paired for another user", i.dir)
	}
	i.context = p.Context
	return nil
}
