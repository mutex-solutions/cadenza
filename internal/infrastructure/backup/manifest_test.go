package backup

import "testing"

func TestAllowedPath(t *testing.T) {
	for p, want := range map[string]bool{"database/cadenza.sqlite": true, "files/sha256/ab/cd": true, "database/events.copy": true,
		"../etc/passwd": false, "files/../../x": false, "/database/x": false, "other/x": false, "files//x": false, "files/a\\b": false} {
		if got := allowedPath(p); got != want {
			t.Errorf("allowedPath(%q) = %v", p, got)
		}
	}
}

func TestManifestCheck(t *testing.T) {
	m := Manifest{Format: Format, Entries: []Entry{{Path: "database/x", Size: 2, SHA256: "aa"}}}
	if err := m.check(map[string]Entry{"database/x": {Path: "database/x", Size: 2, SHA256: "aa"}}); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]map[string]Entry{
		"missing": {}, "changed": {"database/x": {Size: 2, SHA256: "bb"}},
		"extra": {"database/x": {Size: 2, SHA256: "aa"}, "database/y": {}},
	} {
		if err := m.check(got); err == nil {
			t.Errorf("%s must fail", name)
		}
	}
	m.Format = 2
	if err := m.check(nil); err == nil {
		t.Fatal("another format must fail")
	}
}

// Database entries must match the engine's tables exactly.
func TestCheckDatabase(t *testing.T) {
	pg := func(tables []string, paths ...string) Manifest {
		m := Manifest{Engine: "postgres", Tables: tables}
		for _, p := range paths {
			m.Entries = append(m.Entries, Entry{Path: p})
		}
		return m
	}
	if err := pg([]string{"a", "b"}, "database/a.copy", "database/b.copy", "files/sha256/ab/cd").checkDatabase(); err != nil {
		t.Fatal(err)
	}
	for name, m := range map[string]Manifest{
		"twice":        pg([]string{"a", "a"}, "database/a.copy"),
		"no copy":      pg([]string{"a", "b"}, "database/a.copy"),
		"stray file":   pg([]string{"a"}, "database/a.copy", "database/z.copy"),
		"path in name": pg([]string{"../a"}, "database/../a.copy"),
		"sqlite extra": {Engine: "sqlite", Entries: []Entry{{Path: sqliteFile}, {Path: "database/x"}}},
		"sqlite none":  {Engine: "sqlite"},
		"unknown":      {Engine: "mysql"},
	} {
		if err := m.checkDatabase(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Every file must be listed once and counted: a restore goes by the count, so
// a wrong one would leave the files out and still say success.
func TestManifestListsEachFileOnceAndCountsThem(t *testing.T) {
	db := Entry{Path: sqliteFile, SHA256: "aa"}
	a, b := Entry{Path: "files/sha256/aa/bb", SHA256: "aabb"}, Entry{Path: "files/sha256/cc/dd", SHA256: "ccdd"}
	got := map[string]Entry{db.Path: db, a.Path: a, b.Path: b}
	good := Manifest{Format: Format, Storage: StorageDisk, Files: 2, Entries: []Entry{db, a, b}}
	if err := good.check(got); err != nil {
		t.Fatal(err)
	}
	twice := good
	twice.Entries = []Entry{db, a, a}
	if err := twice.check(got); err == nil {
		t.Error("a file listed twice hides one that was never checked")
	}
	for _, n := range []int{0, 1, 3} {
		wrong := good
		wrong.Files = n
		if err := wrong.check(got); err == nil {
			t.Errorf("2 files counted as %d: accepted", n)
		}
	}
	inS3 := good
	inS3.Storage = StorageS3
	if err := inS3.check(got); err == nil {
		t.Error("files in the archive of a server that keeps them in S3: accepted")
	}
}
