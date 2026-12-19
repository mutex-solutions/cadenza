package turnstile

import (
	"crypto/sha256"
	"sync"
	"time"
)

// tokenLife is how long Cloudflare accepts a token: a used one is
// remembered at least this long.
const tokenLife = 5 * time.Minute

// usedTokens remembers the tokens that passed a check, by hash, for
// tokenLife, so one token passes once however close together its checks
// come. One server process does all the checking, so memory is enough.
type usedTokens struct {
	mu   sync.Mutex
	seen map[[sha256.Size]byte]time.Time
}

func newUsedTokens() *usedTokens { return &usedTokens{seen: map[[sha256.Size]byte]time.Time{}} }

// claim records token as used at now; false if it was used already.
func (u *usedTokens) claim(token string, now time.Time) bool {
	h := sha256.Sum256([]byte(token))
	u.mu.Lock()
	defer u.mu.Unlock()
	for k, at := range u.seen {
		if now.Sub(at) >= tokenLife {
			delete(u.seen, k)
		}
	}
	if _, ok := u.seen[h]; ok {
		return false
	}
	u.seen[h] = now
	return true
}
