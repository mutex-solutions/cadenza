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
