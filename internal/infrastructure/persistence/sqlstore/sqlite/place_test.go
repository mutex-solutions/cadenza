package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// placeOf opens the database at path and names it.
func placeOf(t *testing.T, path string) string {
	t.Helper()
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.Place(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// The database is the same after a restart, and another one when its file is
// a copy, also at the same path.
func TestPlaceTellsACopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cadenza.db")
	first := placeOf(t, path)
	if again := placeOf(t, path); again != first {
		t.Errorf("after a restart %q, before %q", again, first)
	}
	elsewhere := path + ".copy"
	if err := copyFile(path, elsewhere); err != nil {
		t.Fatal(err)
	}
	if p := placeOf(t, elsewhere); p == first {
		t.Errorf("a copy has the same name %q", p)
	}
	if err := os.Rename(elsewhere, path); err != nil {
		t.Fatal(err)
	}
	if p := placeOf(t, path); p == first {
		t.Errorf("a copy put in its place has the same name %q", p)
	}
	if p := placeOf(t, ":memory:"); p != "memory" {
		t.Errorf("in memory: %q", p)
	}
}

// A file that is gone has no name, so that the update check does nothing.
func TestPlaceOfAFileThatIsGone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cadenza.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if p, err := s.Place(context.Background()); err == nil {
		t.Errorf("named %q", p)
	}
}
