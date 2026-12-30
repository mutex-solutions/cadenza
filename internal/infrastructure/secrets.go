package infrastructure

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/sealed"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const (
	fileSigningKey = "file_signing_seed"
	addressKey     = "address_key"
)

// storedSetting returns a stored setting, "" when there is none.
func storedSetting(ctx context.Context, st sqlstore.Settings, key string) (string, error) {
	v, err := st.GetSetting(ctx, key)
	if kernel.Is(err, kernel.KindNotFound) {
		return "", nil
	}
	return v, err
}

// storedSecret returns a stored random secret, creating it on first start.
func storedSecret(ctx context.Context, st sqlstore.Settings, key string) (string, error) {
	v, err := storedSetting(ctx, st, key)
	if err != nil || v != "" {
		return v, err
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	v = hex.EncodeToString(b)
	return v, st.SetSetting(ctx, key, v)
}

// FileSigningKey is the key that signs exported .cadenza files, created on
// first start and kept in the settings.
func FileSigningKey(ctx context.Context, st sqlstore.Settings) (ed25519.PrivateKey, error) {
	seedHex, err := storedSecret(ctx, st, fileSigningKey)
	if err != nil {
		return nil, err
	}
	seed, err := hex.DecodeString(seedHex)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("the stored file signing key is malformed")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// AddressSealer seals the addresses of links with a key created on first start
// and kept in the settings.
func AddressSealer(ctx context.Context, st sqlstore.Settings) (sharing.Sealer, error) {
	keyHex, err := storedSecret(ctx, st, addressKey)
	if err != nil {
		return nil, err
	}
	key, err := hex.DecodeString(keyHex)
	if err != nil {
		return nil, fmt.Errorf("the stored key for addresses is malformed")
	}
	return sealed.New(key)
}
