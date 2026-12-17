// Package relaytest is a stand-in for the push relay (client/services/relay)
// that implements the same protocol in Go, so the server's tests run
// against it without Node or Cloudflare. Only tests import it.
package relaytest

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
)

// handleAAD binds a sealed handle to its purpose.
var handleAAD = []byte("cadenza-relay-handle-v1")

// LegacyHandleIssuedAt is when handles first carried a lifetime (2026-12-16
// 00:00 UTC). Handles sealed before then have no iat/exp; the relay treats
// them as issued then, so they work during the migration window and expire
// HandleTTLSeconds later.
const LegacyHandleIssuedAt int64 = 1797379200

// Sealed is what a handle holds: the native push token, the server it was
// made for, and its lifetime in Unix seconds. Zero iat/exp seals a legacy
// handle as the relay did before lifetimes existed.
type Sealed struct {
	Platform string `json:"p"` // "fcm" or "apns"
	Token    string `json:"t"`
	Server   string `json:"s"`
	Iat      int64  `json:"iat,omitempty"`
	Exp      int64  `json:"exp,omitempty"`
}

// Seal makes a handle with a random nonce.
func Seal(key []byte, s Sealed) (string, error) {
	iv := make([]byte, 12)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	return SealWithIV(key, iv, s)
}

// SealWithIV makes a handle with the given 12-byte nonce (for test vectors):
// base64url(nonce || AES-256-GCM(key, nonce, JSON(s), handleAAD)).
func SealWithIV(key, iv []byte, s Sealed) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	plain, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	out := append(append([]byte(nil), iv...), gcm.Seal(nil, iv, plain, handleAAD)...)
	return base64.RawURLEncoding.EncodeToString(out), nil
}

// Open reads a handle made with key.
func Open(key []byte, handle string) (Sealed, error) {
	var s Sealed
	raw, err := base64.RawURLEncoding.DecodeString(handle)
	if err != nil || len(raw) < 12+16 {
		return s, errors.New("malformed handle")
	}
	gcm, err := newGCM(key)
	if err != nil {
		return s, err
	}
	plain, err := gcm.Open(nil, raw[:12], raw[12:], handleAAD)
	if err != nil {
		return s, errors.New("handle not made by this relay")
	}
	return s, json.Unmarshal(plain, &s)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
