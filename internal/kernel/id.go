package kernel

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"strings"
)

// idEncoding is lowercase base32 without padding: ids are short, URL-safe and
// easy to read aloud.
var idEncoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// Id lengths after the prefix: new ids carry 128 random bits so nobody can
// guess one; ids made before v0.2 carry 80 and keep working.
const (
	idChars       = 26 // 16 bytes in base32
	legacyIDChars = 16 // 10 bytes in base32
)

// NewID returns prefix + "_" + 26 random characters (128 bits), e.g. "t_k3j…".
func NewID(prefix string) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("kernel: crypto/rand failed: " + err.Error())
	}
	return prefix + "_" + idEncoding.EncodeToString(b[:])
}

// DerivedID returns a stable id with prefix for seed, in the same shape as
// NewID. The same prefix and seed always give the same id, so a retried
// side effect can find what its first attempt recorded.
func DerivedID(prefix, seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return prefix + "_" + idEncoding.EncodeToString(sum[:16])
}

// HasPrefix reports whether id was made by NewID with this prefix, today or
// before v0.2 (shorter ids).
func HasPrefix(id, prefix string) bool {
	rest, ok := strings.CutPrefix(id, prefix+"_")
	if !ok || (len(rest) != idChars && len(rest) != legacyIDChars) {
		return false
	}
	for _, c := range rest {
		if (c < 'a' || c > 'z') && (c < '2' || c > '7') {
			return false
		}
	}
	return true
}

// PlainWord reports whether s is 1 to 128 ASCII letters, digits, _ and -, as
// every id is, also the shorter ones of older servers.
func PlainWord(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

// HintWord reports whether s is one word of a command as it stands: a shell
// changes nothing in it, and it is no flag.
func HintWord(s string) bool { return PlainWord(s) && s[0] != '-' }

// OwnerID identifies the person who owns everything. Cadenza has one owner
// today; every record carries it so more users can be added later.
type OwnerID string

// RandomStart is a number to count up from that nobody counted from before:
// from 1 to 2^52, so that JavaScript holds it and all that follow exactly.
func RandomStart() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("kernel: crypto/rand failed: " + err.Error())
	}
	return int64(binary.BigEndian.Uint64(b[:])>>12) + 1
}
