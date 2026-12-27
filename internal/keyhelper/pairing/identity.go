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

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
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
	admin   keywire.Admin   // the strongest warning it knows of, also one that could not be saved
}

// Load gives the identity kept in dir, the helper's own folder, or makes a new
// one in an empty folder. user is the one whose programs may ask. A pairing
// made for another user is refused: the person compared words that name them.
func Load(dir, user string) (keyhelper.Identity, error) {
	i, err := load(dir, user)
	if err != nil {
		return nil, err
	}
	return i, nil
}

func load(dir, user string) (*identity, error) {
	seed, err := read(dir, keyhelper.IdentityFile, keyhelper.PrivateMode)
	if errors.Is(err, fs.ErrNotExist) {
		seed, err = newSeed(dir)
	}
	if err != nil {
		return nil, err
	}
	if len(seed) != ed25519.SeedSize {
		return nil, damaged(filepath.Join(dir, keyhelper.IdentityFile))
	}
	key := ed25519.NewKeyFromSeed(seed)
	clear(seed)
	if err := sweep(dir, keyhelper.IdentityFile, keyhelper.PairingFile, keyhelper.AdminFile); err != nil {
		return nil, err
	}
	i := &identity{dir: dir, user: user, system: runtime.GOOS, public: key.Public().(ed25519.PublicKey), now: time.Now, admin: keywire.AdminNo,
		sign: func(message []byte) []byte { return ed25519.Sign(key, message) }}
	if err := i.readPairing(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return i, nil
}

// newSeed makes and keeps a private key. Files of an identity without its key
// are left from a reset that was cut off, so they don't pass to a new one.
func newSeed(dir string) ([]byte, error) {
	for _, name := range []string{keyhelper.PairingFile, keyhelper.AdminFile} {
		_, err := os.Lstat(filepath.Join(dir, name)) //nolint:gosec // the helper's own folder
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s: %s is there without %s; run cadenza-keyhelper reset", dir, name, keyhelper.IdentityFile)
		}
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	return seed, keep(dir, keyhelper.IdentityFile, keyhelper.PrivateMode, seed, os.Link)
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
		return keywire.Signed{}, keyhelper.ErrNotHTTPS
	}
	if (i.context == keywire.Context{}) {
		if err := i.keepPairing(c); err != nil {
			return keywire.Signed{}, err
		}
	}
	if i.context != c {
		return keywire.Signed{}, keyhelper.ErrPaired
	}
	return i.statement(c)
}

// keepPairing ties the helper to c. A pairing that is on disk already stays:
// an earlier try got that far and then failed, so it is read instead.
func (i *identity) keepPairing(c keywire.Context) error {
	s, err := i.statement(c)
	if err != nil {
		return err
	}
	b, err := json.Marshal(keywire.Post{Statement: string(s.Body), Sig: keywire.Base64(s.Sig)})
	if err != nil {
		return err
	}
	err = keep(i.dir, keyhelper.PairingFile, keyhelper.PublicMode, b, os.Link)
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
	if err != nil {
		return err
	}
	if !p.Public.Equal(i.public) || !keywire.CanonicalHTTPS(p.Server) {
		return damaged(filepath.Join(i.dir, keyhelper.PairingFile))
	}
	if p.User != i.user {
		return fmt.Errorf("%s: paired for the user %s; run cadenza-keyhelper reset to pair for another", i.dir, p.User)
	}
	i.context = p.Context
	return nil
}

func (i *identity) RememberAdmin(fresh keywire.Admin) (keywire.Admin, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.admin = keywire.Strongest(i.admin, fresh)
	kept, err := readAdmin(i.dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	i.admin = keywire.Strongest(i.admin, kept)
	if err != nil || i.admin != kept {
		if err := keep(i.dir, keyhelper.AdminFile, keyhelper.PrivateMode, adminLine(i.admin), os.Rename); err != nil {
			return "", err
		}
	}
	return i.admin, nil
}

func adminLine(a keywire.Admin) []byte { return []byte(`{"admin":"` + string(a) + `"}` + "\n") }

// readAdmin knows the three lines adminLine writes and no other.
func readAdmin(dir string) (keywire.Admin, error) {
	b, err := read(dir, keyhelper.AdminFile, keyhelper.PrivateMode)
	if err != nil {
		return keywire.AdminNo, err
	}
	for _, a := range []keywire.Admin{keywire.AdminNo, keywire.AdminUnknown, keywire.AdminYes} {
		if string(b) == string(adminLine(a)) {
			return a, nil
		}
	}
	return "", damaged(filepath.Join(dir, keyhelper.AdminFile))
}
