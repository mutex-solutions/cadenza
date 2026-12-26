package migrated

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// memoryDSN is how the store's DSN for a database in memory starts.
const memoryDSN = "file::memory:"

// Driver wraps SQLite's driver (a sqlstore.DriverWrapper): every new database
// in memory starts as a copy of the migrated one. Files are left alone: use
// File before the store opens one.
func Driver(d driver.Driver) driver.Driver { return copying{d} }

// File puts a migrated database at path, for a test of something that opens
// a database file itself.
func File(t testing.TB, path string) {
	t.Helper()
	img, err := image()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, img, 0o600); err != nil {
		t.Fatal(err)
	}
}

type copying struct{ driver.Driver }

// Open opens dsn and fills it with the migrated database.
func (c copying) Open(dsn string) (driver.Conn, error) {
	conn, err := c.Driver.Open(dsn)
	if err != nil || !strings.HasPrefix(dsn, memoryDSN) {
		return conn, err
	}
	img, err := image()
	if err == nil {
		err = load(conn, img)
	}
	if err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	return &preparedConn{conn.(sqliteConn), make(map[string]*statement)}, nil
}

func load(conn any, img []byte) error {
	c, ok := conn.(interface{ Deserialize(buf []byte) error })
	if !ok {
		return fmt.Errorf("the SQLite driver's %T can't load a database", conn)
	}
	return c.Deserialize(img)
}

// image is a migrated database as bytes, made once.
var image = sync.OnceValues(func() ([]byte, error) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", memoryDSN+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // each connection to memory is a database of its own
	if err := sqlstore.Migrate(ctx, db, "sqlite"); err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	var img []byte
	err = conn.Raw(func(c any) error {
		s, ok := c.(interface{ Serialize() ([]byte, error) })
		if !ok {
			return fmt.Errorf("the SQLite driver's %T can't save a database", c)
		}
		img, err = s.Serialize()
		return err
	})
	return img, err
})
