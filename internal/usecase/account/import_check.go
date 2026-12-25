package account

import (
	"archive/zip"
	"encoding/json"
	"sort"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// checkCounts refuses an export whose tables or files differ from what its
// manifest counts. An import replaces the account's settings, and a settings
// row missing from a damaged or edited export would otherwise reset that
// setting to its default: a broader access level than the export's.
func checkCounts(m Manifest, tables []Table, blobs map[string]*zip.File) error {
	got := map[string]int{}
	for _, t := range tables {
		got[t.Name] = len(t.Rows)
	}
	names := map[string]bool{}
	for n := range got {
		names[n] = true
	}
	for n := range m.Tables {
		names[n] = true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		if got[n] != m.Tables[n] {
			return kernel.Invalid("the export is damaged: its manifest counts %d %s rows, it has %d", m.Tables[n], n, got[n]).
				WithFix("export it again from the server it came from")
		}
	}
	if len(blobs) != m.Files {
		return kernel.Invalid("the export is damaged: its manifest counts %d files, it has %d", m.Files, len(blobs)).
			WithFix("export it again from the server it came from")
	}
	return nil
}

// settingChecks are the account settings an export carries, with the rule
// a settings change applies to each: an import must not set what Settings
// can't.
var settingChecks = map[string]struct {
	column string
	check  func(int) error
}{
	"access_levels": {"level", func(n int) error {
		_, err := permissiondomain.ParseLevel(n)
		return err
	}},
	"retention_settings": {"archived_days", librarydomain.CheckRetention},
	"picture_settings": {"sharp", func(n int) error {
		if n != 0 && n != 1 {
			return kernel.Invalid("pictures are kept sharp (1) or made smaller (0), not %d", n)
		}
		return nil
	}},
}

func checkSettings(tables []Table) error {
	for _, t := range tables {
		rule, ok := settingChecks[t.Name]
		if !ok {
			continue
		}
		if len(t.Rows) > 1 {
			return kernel.Invalid("the export has %d %s rows; an account has one", len(t.Rows), t.Name).
				WithFix("export it again from the server it came from")
		}
		for _, r := range t.Rows {
			n, ok := r[rule.column].(json.Number)
			if !ok {
				return kernel.Invalid("the export is damaged: %s.%s is not a number", t.Name, rule.column)
			}
			v, err := n.Int64()
			if err != nil {
				return kernel.Invalid("the export is damaged: %s.%s %v is not a whole number", t.Name, rule.column, n)
			}
			if err := rule.check(int(v)); err != nil {
				return err
			}
		}
	}
	return nil
}
