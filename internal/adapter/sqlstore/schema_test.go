package sqlstore

import (
	"database/sql/driver"
	"testing"

	_ "modernc.org/sqlite" // the driver OpenDB wraps
)

func TestSchemaDigestIsStableAndShort(t *testing.T) {
	a, err := SchemaDigest()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := SchemaDigest()
	if a != b || len(a) != 16 {
		t.Fatalf("digest %q then %q", a, b)
	}
}

// countingDriver counts the connections it opens.
type countingDriver struct {
	driver.Driver
	opened int
}

func (d *countingDriver) Open(dsn string) (driver.Conn, error) {
	d.opened++
	return d.Driver.Open(dsn)
}

func TestOpenDBUsesTheWrapper(t *testing.T) {
	var wrapped *countingDriver
	db, err := OpenDB("sqlite", "file::memory:", func(d driver.Driver) driver.Driver {
		wrapped = &countingDriver{Driver: d}
		return wrapped
	})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	if wrapped == nil || wrapped.opened != 1 {
		t.Fatalf("wrapper not used: %+v", wrapped)
	}
}

func TestOpenDBWithoutWrapperIsPlain(t *testing.T) {
	db, err := OpenDB("sqlite", "file::memory:", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
}
