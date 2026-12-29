package app

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/infrastructure"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/pkg/sealed"
)

// errKeyFile marks a key file that could not be read; the caller names the file.
var errKeyFile = errors.New("cannot read the key file")

func readKey(value, path string) ([]byte, error) {
	if path != "" {
		if value != "" {
			return nil, errors.New("set only one of CADENZA_SECRET_KEY and CADENZA_SECRET_KEY_FILE")
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("%w %s; check its path and permissions", errKeyFile, path)
		}
		value = string(b)
		if len(value) != sealed.KeySize {
			value = strings.TrimSuffix(strings.TrimSuffix(value, "\n"), "\r")
		}
	} else if value == "" {
		return nil, nil
	}
	if len(value) == sealed.KeySize {
		return []byte(value), nil
	}
	if b, err := hex.DecodeString(value); err == nil && len(b) == sealed.KeySize {
		return b, nil
	}
	return nil, errors.New("CADENZA_SECRET_KEY must be 32 bytes or 64 hexadecimal digits")
}

// newDatabaseInDataDir reports whether this start makes a database in the
// folder of an automatic key. Elsewhere the folder may be emptied while the
// database stays, and a server that lost its key does not start. A server that
// already runs gets no key by itself: the backups its owner makes would need a
// file they don't know of.
func (c Config) newDatabaseInDataDir() bool {
	file, ok := strings.CutPrefix(c.Database, "sqlite:")
	file, _, _ = strings.Cut(file, "?")
	if !ok || filepath.Dir(filepath.Clean(file)) != filepath.Clean(c.DataDir) {
		return false
	}
	_, err := os.Stat(file)
	return os.IsNotExist(err)
}

func (c *Config) loadKey(get func(string) string) error {
	value, path := get("CADENZA_SECRET_KEY"), get("CADENZA_SECRET_KEY_FILE")
	auto := value == "" && path == "" && get("CADENZA_AUTO_SECRET_KEY") == "1"
	if auto {
		path = filepath.Join(c.DataDir, "secret.key")
		if _, err := os.Stat(path); os.IsNotExist(err) {
			if c.newDatabaseInDataDir() {
				c.autoKey = path
			}
			return nil
		}
	}
	key, err := readKey(value, path)
	if errors.Is(err, errKeyFile) {
		if auto {
			return fmt.Errorf("cannot read the automatic key %s; check its path and permissions", path)
		}
		return errors.New("cannot read CADENZA_SECRET_KEY_FILE; it takes the path of a file, not the key itself; check the path and permissions")
	}
	c.secretKey = key
	if len(key) > 0 {
		c.keyPlace = "CADENZA_SECRET_KEY"
		if path != "" {
			c.keyPlace, err = filepath.Abs(path)
		}
	}
	return err
}

// KeyPlace says where the server key is, for the person who has to keep a
// copy of it: its file, or the setting that holds it. It is "" without a key.
func (c Config) KeyPlace() string { return c.keyPlace }

// KeyFingerprint identifies the key, not the server, in backup reports.
func (c Config) KeyFingerprint() string { return sqlstore.Fingerprint(c.secretKey) }

// ChangeKeys claims the database without starting any service or background job.
func (c Config) ChangeKeys(ctx context.Context, action, arg string) error {
	s := infrastructureSettings(c, "")
	switch action {
	case "rewrap":
		key, err := readKey("", arg)
		if err != nil {
			return err
		}
		if len(key) == 0 {
			return errors.New("name the new key file")
		}
		s.NextKey = key
		s.AutoKey = ""
	case "renew":
		s.Renew = arg
	default:
		return errors.New("use keys rewrap FILE or keys renew NAME")
	}
	_, closeDB, err := infrastructure.OpenDatabase(ctx, s, nil, slog.New(slog.DiscardHandler))
	if err == nil {
		closeDB()
	}
	return err
}
