package server

import (
	"context"
	"database/sql/driver"
	"io"
	"log/slog"
	"testing"
)

// openCounter counts the database connections it opens.
type openCounter struct {
	driver.Driver
	opened *int
}

func (d openCounter) Open(name string) (driver.Conn, error) {
	*d.opened++
	return d.Driver.Open(name)
}

func TestWithDriverWrapperWrapsTheDatabase(t *testing.T) {
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": t.TempDir()}))
	if err != nil {
		t.Fatal(err)
	}
	opened := 0
	wrap := func(d driver.Driver) driver.Driver { return openCounter{Driver: d, opened: &opened} }
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)), WithDriverWrapper(wrap))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if opened == 0 {
		t.Fatal("the server did not open the database through the wrapper")
	}
}
