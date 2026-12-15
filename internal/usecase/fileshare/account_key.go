package fileshare

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// accountKey is the key owner signs files with, derived from the server's
// key. Each account has its own, so a file another account on this server
// exported never passes as the owner's own (M8).
func (s *Service) accountKey(owner kernel.OwnerID) ed25519.PrivateKey {
	mac := hmac.New(sha256.New, s.d.Key.Seed())
	mac.Write([]byte("cadenza file signing key:" + string(owner)))
	return ed25519.NewKeyFromSeed(mac.Sum(nil))
}

// ownKey is the public half of owner's signing key, as files carry it.
func (s *Service) ownKey(owner kernel.OwnerID) string {
	return cadenzafile.PublicKey(s.accountKey(owner).Public().(ed25519.PublicKey))
}
