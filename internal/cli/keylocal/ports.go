// Package keylocal holds the CLI's identity, clock and secret ports.
package keylocal

import (
	"crypto/ed25519"

	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Secret is a value in memory that can be wiped.
type Secret interface {
	Bytes() []byte
	Wipe()
}

// What the parts tell each other.
var (
	ErrPaired   = errors.New("already paired") // the helper belongs to another server, account or computer
	ErrNotHTTPS = errors.New("not https")      // the server's address is not an https origin
)

// Identity is the helper's own key pair and the server it belongs to.
type Identity interface {
	ID() string
	Public() ed25519.PublicKey
	Paired() bool
	Context() keywire.Context
	// Pair ties the helper to c, on disk before it answers. For the c it is
	// tied to already it answers again, with a fresh statement and the same
	// key. ErrNotHTTPS comes first, then ErrPaired for any other c.
	Pair(c keywire.Context) (keywire.Signed, error)
	Sign(prefix string, body []byte) []byte
}

// Clock has the time of day, and the time passed counting sleep.
type Clock interface {
	Now() time.Time
	Awake() time.Duration
}

// File names and permissions inside a private identity directory.
const (
	IdentityFile = "identity.key"
	PairingFile  = "pairing.json"
	PrivateMode  = 0600
	PublicMode   = 0644
)
