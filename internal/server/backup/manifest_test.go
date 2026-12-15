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

// Database entries must match the engine's tables exactly (review of #42, M3).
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
