package accessdomain

import (
	"crypto/rand"
	"math/big"
	"strings"
)

// codeAlphabet leaves out characters that are easy to confuse: 0/O, 1/I/L, 5/S, 8/B.
const codeAlphabet = "ACDEFGHJKMNPQRTUVWXYZ234679"

// Code lengths: a pairing or Local-mode device code, and a device or
// connection code on a Public server, where anyone with an account can type
// codes.
const (
	ShortCode = 6
	LongCode  = 8
)

// NewPairingCode returns a code like "KQ7-4XM": 6 characters, about 28 bits,
// valid for PairingTTL. Short-lived and rate-limited, so that is enough.
func NewPairingCode() string { return NewCode(ShortCode) }

// NewCode returns a code of n characters (ShortCode or LongCode) with a dash
// in the middle: "KQ7-4XM" or "KQ7M-4XRT" (about 38 bits).
func NewCode(n int) string {
	var b strings.Builder
	for i := range n {
		if i == n/2 {
			b.WriteByte('-')
		}
		k, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeAlphabet))))
		if err != nil {
			panic("access: crypto/rand failed: " + err.Error())
		}
		b.WriteByte(codeAlphabet[k.Int64()])
	}
	return b.String()
}

// NormalizeCode accepts what a person types: any case, with or without the
// dash or spaces.
func NormalizeCode(s string) string {
	s = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(s))
	if len(s) != ShortCode && len(s) != LongCode {
		return s
	}
	return s[:len(s)/2] + "-" + s[len(s)/2:]
}
