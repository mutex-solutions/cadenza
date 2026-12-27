package infrastructure

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/webpush"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/sealed"
)

func configureKeys(ctx context.Context, s Settings, st Store, log *slog.Logger) error {
	next := s.NextKey
	if next == nil {
		next = s.SecretKey
	}
	if s.AutoKey != "" {
		// Before creating a file, check that this isn't a wrapped database whose
		// original key file was lost. Never overwrite an existing file.
		if err := st.ConfigureSecrets(ctx, nil, nil, nil); err != nil {
			return err
		}
		key, err := makeKeyFile(s.AutoKey)
		if err != nil {
			return err
		}
		next = key
		if log != nil {
			log.Warn("Made the server key. A backup can't be restored without it: keep a copy apart from your backups.", "file", s.AutoKey)
		}
	}
	if next == nil && log != nil {
		log.Warn("Server secrets are not wrapped. Set CADENZA_SECRET_KEY or CADENZA_SECRET_KEY_FILE.")
	}
	var renew map[string]string
	if s.Renew != "" {
		if !sqlstore.SecretSetting(s.Renew) {
			return errors.New("unknown server key; see keys --help")
		}
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		renew = map[string]string{s.Renew: hex.EncodeToString(b)}
		switch s.Renew {
		case sqlstore.HandleSecret:
			renew[s.Renew] = kernel.NewSecret("")
		case "vapid_private":
			pub, priv, err := webpush.GenerateVAPIDKeys()
			if err != nil {
				return err
			}
			renew["vapid_public"], renew[s.Renew] = pub, priv
		}
	}
	return st.ConfigureSecrets(ctx, s.SecretKey, next, renew)
}

func makeKeyFile(path string) ([]byte, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	b := make([]byte, sealed.KeySize)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	_, err = f.WriteString(hex.EncodeToString(b) + "\n")
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return nil, err
	}
	return b, nil
}
