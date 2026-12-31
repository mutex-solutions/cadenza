// An answer is one fixed-size envelope, even for a single token.

package keywire

import (
	"bytes"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/binary"
	"math"
	"unicode"
	"unicode/utf8"
)

// MaxValue and SealedSize count bytes, before base64 encoding.
const (
	MaxValue   = 4096
	headSize   = 9 // the duration, when the person answered, and how many values
	plainSize  = headSize + MaxFields*(2+MaxValue)
	SealedSize = 1120 + plainSize + 16
)

// AnswerInfo binds the ciphertext to the exact bytes that were signed.
func AnswerInfo(request []byte) []byte {
	sum := sha256.Sum256(request)
	return append([]byte("cadenza key answer v3\n"), sum[:]...)
}

// goodValue counts a short value in letters, as the card does.
func goodValue(f Field, v []byte) bool {
	return len(v) > 0 && (f.Kind == Username || utf8.RuneCount(v) >= 4) && len(v) <= MaxValue && utf8.Valid(v) && !bytes.ContainsFunc(v, func(c rune) bool { return unicode.IsControl(c) || c == '\u2028' || c == '\u2029' })
}

func scope(request []byte, d Duration) (Request, error) {
	r, err := ParseRequest(request)
	if err != nil || !d.Valid() || d > r.Duration || r.IsPasskey() {
		return Request{}, ErrMalformed
	}
	return r, nil
}

// Seal is the test counterpart of the card. at is when the person answered, in
// Unix seconds. Seconds and lengths are big endian.
func Seal(request []byte, values [][]byte, d Duration, at int64) ([]byte, error) {
	r, err := scope(request, d)
	if err != nil || len(values) != len(r.Fields) || at < 0 || at > math.MaxUint32 {
		return nil, ErrMalformed
	}
	pub, err := hpke.MLKEM768X25519().NewPublicKey(r.Key)
	if err != nil {
		return nil, ErrMalformed
	}
	plain := make([]byte, plainSize)
	defer clear(plain)
	binary.BigEndian.PutUint32(plain, uint32(d)) //nolint:gosec // scope permits at most a day
	binary.BigEndian.PutUint32(plain[4:], uint32(at))
	plain[8] = byte(len(values)) //nolint:gosec // at most MaxFields
	rest := plain[headSize:]
	for i, value := range values {
		if !goodValue(r.Fields[i], value) {
			return nil, ErrMalformed
		}
		binary.BigEndian.PutUint16(rest, uint16(len(value))) //nolint:gosec // at most MaxValue
		copy(rest[2:], value)
		rest = rest[2+len(value):]
	}
	sealed, err := hpke.Seal(pub, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), AnswerInfo(request), plain)
	if err != nil {
		return nil, ErrMalformed
	}
	return sealed, nil
}

// Open returns views into distinct keeper-owned buffers, and when the person
// answered by the clock of their device, in Unix seconds. Nothing is copied
// until the whole answer fits. The caller wipes dst after use.
func Open(dst [][]byte, k hpke.PrivateKey, request, sealed []byte, d Duration) (values [][]byte, at int64, err error) {
	r, err := scope(request, d)
	if err != nil || len(dst) != len(r.Fields) || len(sealed) != SealedSize || k == nil || !bytes.Equal(k.PublicKey().Bytes(), r.Key) {
		return nil, 0, ErrMalformed
	}
	plain, err := hpke.Open(k, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), AnswerInfo(request), sealed)
	if err != nil {
		return nil, 0, ErrMalformed
	}
	defer clear(plain)
	if len(plain) != plainSize {
		return nil, 0, ErrMalformed
	}
	values, err = unpack(dst, r, plain, d)
	return values, int64(binary.BigEndian.Uint32(plain[4:])), err
}

func unpack(dst [][]byte, r Request, plain []byte, d Duration) ([][]byte, error) {
	if Duration(binary.BigEndian.Uint32(plain)) != d || int(plain[8]) != len(dst) {
		return nil, ErrMalformed
	}
	rest := plain[headSize:]
	values := make([][]byte, len(dst))
	for i, f := range r.Fields {
		if len(rest) < 2 {
			return nil, ErrMalformed
		}
		n := int(binary.BigEndian.Uint16(rest))
		rest = rest[2:]
		if n > len(rest) || n > len(dst[i]) || !goodValue(f, rest[:n]) {
			return nil, ErrMalformed
		}
		values[i] = rest[:n]
		rest = rest[n:]
	}
	if len(bytes.Trim(rest, "\x00")) != 0 {
		return nil, ErrMalformed
	}
	for i, v := range values {
		copy(dst[i], v)
		values[i] = dst[i][:len(v):len(v)]
	}
	return values, nil
}
