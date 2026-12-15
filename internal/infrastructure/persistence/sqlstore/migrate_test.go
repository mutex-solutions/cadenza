package sqlstore

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Two schema files with one version (two branches that each added one) must
// fail loudly instead of one of them never running.
func TestMigrationsRefuseDuplicateVersions(t *testing.T) {
	fsys := fstest.MapFS{
		"schema/sqlite/0001_init.sql":   {Data: []byte("CREATE TABLE a (x INT);")},
		"schema/sqlite/0002_one.sql":    {Data: []byte("CREATE TABLE b (x INT);")},
		"schema/sqlite/0002_other.sql":  {Data: []byte("CREATE TABLE c (x INT);")},
		"schema/postgres/0001_init.sql": {Data: []byte("CREATE TABLE a (x INT);")},
	}
	if _, err := migrations(fsys, "sqlite"); err == nil || !strings.Contains(err.Error(), "same version 2") {
		t.Fatalf("duplicate versions: %v", err)
	}
	ms, err := migrations(fsys, "postgres")
	if err != nil || len(ms) != 1 || ms[0].version != 1 {
		t.Fatalf("postgres: %+v, %v", ms, err)
	}
}

// The shipped schema has one file per version, the same versions on both engines.
func TestShippedMigrationsAreUnique(t *testing.T) {
	lite, err := migrations(schemaFS, "sqlite")
	if err != nil {
		t.Fatal(err)
	}
	pg, err := migrations(schemaFS, "postgres")
	if err != nil {
		t.Fatal(err)
	}
	if len(lite) != len(pg) {
		t.Fatalf("sqlite has %d migrations, postgres %d", len(lite), len(pg))
	}
	for i := range lite {
		if lite[i].version != pg[i].version {
			t.Errorf("migration %d: sqlite version %d, postgres %d", i, lite[i].version, pg[i].version)
		}
	}
}
