package infrastructure

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const fileSigningKey = "file_signing_seed"

// settingOr returns a stored setting, or def when it is unset.
func settingOr(ctx context.Context, st sqlstore.Settings, key, def string) (string, error) {
	v, err := st.GetSetting(ctx, key)
	if kernel.Is(err, kernel.KindNotFound) {
		return def, nil
	}
	return v, err
}

// storedSecret returns a stored random secret, creating it on first start.
func storedSecret(ctx context.Context, st sqlstore.Settings, key string) (string, error) {
	v, err := settingOr(ctx, st, key, "")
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
