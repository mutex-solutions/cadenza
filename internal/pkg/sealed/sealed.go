// Package sealed keeps short texts so that only the holder of a key reads
// them: the address of a link, which its owner may copy again later.
package sealed

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
)

// KeySize is the size of a Box's key in bytes.
const KeySize = 32

// version starts every sealed text, so another form can follow it.
const version = "v1."

// ErrUnreadable is a text that was sealed with another key or for another
// use, or was changed since.
var ErrUnreadable = errors.New("sealed: the text can't be opened with this key")

// Box seals and opens texts with one key (AES-256-GCM).
type Box struct{ aead cipher.AEAD }

// New returns the Box of a key.
func New(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("sealed: the key has %d bytes, not %d", len(key), KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead}, nil
}

// Seal hides text. use names what it belongs to, such as a row's id: Open
// needs the same, so a sealed text can't be moved to another row.
func (b *Box) Seal(text, use string) string {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic("sealed: crypto/rand failed: " + err.Error())
	}
	return version + base64.RawURLEncoding.EncodeToString(b.aead.Seal(nonce, nonce, []byte(text), []byte(use)))
}

// Open is the text Seal hid for use, or ErrUnreadable.
func (b *Box) Open(hidden, use string) (string, error) {
	if len(hidden) < len(version) || hidden[:len(version)] != version {
		return "", ErrUnreadable
	}
	raw, err := base64.RawURLEncoding.DecodeString(hidden[len(version):])
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", ErrUnreadable
	}
	text, err := b.aead.Open(nil, raw[:b.aead.NonceSize()], raw[b.aead.NonceSize():], []byte(use))
	if err != nil {
		return "", ErrUnreadable
	}
	return string(text), nil
}
