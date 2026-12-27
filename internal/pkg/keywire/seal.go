package keywire

import (
	"bytes"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/binary"
)

const (
	plainSize  = 1024 // every answer is as long as every other
	maxValue   = 512
	sealedSize = 2160 // the sender's part, then the text and its tag
)

// AnswerInfo ties a sealed answer to the request it is for.
func AnswerInfo(request []byte) []byte {
	sum := sha256.Sum256(request)
	return append([]byte("cadenza key answer v1\n"), sum[:]...)
}

// goodValue: something, not too long, and no letter that ends a header.
func goodValue(v []byte) bool {
	return len(v) > 0 && len(v) <= maxValue && !bytes.ContainsFunc(v, func(c rune) bool { return c < 0x20 })
}

// Seal seals the values for the helper that wrote the request, as the apps do.
// Only tests seal here. This version of a request takes one value.
func Seal(request []byte, values [][]byte) ([]byte, error) {
	r, err := ParseRequest(request)
	if err != nil {
		return nil, err
	}
	if len(values) != 1 || !goodValue(values[0]) {
		return nil, ErrMalformed
	}
	key, err := hpke.MLKEM768X25519().NewPublicKey(r.Key)
	if err != nil {
		return nil, ErrMalformed
	}
	plain := make([]byte, plainSize)
	binary.BigEndian.PutUint16(plain, uint16(len(values[0]))) //nolint:gosec // goodValue: at most maxValue
	copy(plain[2:], values[0])
	return hpke.Seal(key, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), AnswerInfo(request), plain)
}

// Open opens what the person sent for the request, with the key made for it.
// The values lie in one piece of memory of their own: wipe them after use.
func Open(k hpke.PrivateKey, request, sealed []byte) ([][]byte, error) {
	if len(sealed) != sealedSize {
		return nil, ErrMalformed
	}
	plain, err := hpke.Open(k, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), AnswerInfo(request), sealed)
	if err != nil {
		return nil, ErrMalformed
	}
	size := int(binary.BigEndian.Uint16(plain))
	if size > maxValue || !goodValue(plain[2:2+size]) || len(bytes.Trim(plain[2+size:], "\x00")) != 0 {
		clear(plain)
		return nil, ErrMalformed
	}
	return [][]byte{plain[2 : 2+size : 2+size]}, nil
}
