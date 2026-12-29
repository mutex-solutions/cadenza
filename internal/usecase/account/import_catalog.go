package account

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
)

const (
	// maxLeftOut is how many templates and blocks an import names as left out.
	maxLeftOut = 100
	// maxLeftOutName is the longest name a template or block has.
	maxLeftOutName = 40
)

// catalogTables are the tables with definitions and the kind each one holds.
var catalogTables = map[string]string{"templates": "template", "blocks": "block"}

// catalogVersion is one version of a template or block.
type catalogVersion struct {
	LeftOut
	version int
}

// keepUsableCatalog takes out of the tables the versions of templates and
// blocks whose definition no server saved, and returns their names. Without
// the version in use nothing says which other one to use, so then the whole
// template or block goes.
func keepUsableCatalog(ctx context.Context, tables []Table) ([]LeftOut, error) {
	bad := map[catalogVersion]bool{}
	for i, t := range tables {
		kind := catalogTables[t.Name]
		if kind == "" {
			continue
		}
		tables[i].Rows = pruneRows(t.Rows, func(r Row) bool {
			if ctx.Err() != nil || usableDefinition(kind, r) {
				return false
			}
			bad[versionOf(kind, r, "version")] = true
			return true
		})
		if ctx.Err() != nil {
			return nil, stopped(ctx)
		}
	}
	if len(bad) == 0 {
		return nil, nil
	}
	gone := keepHeads(tables, bad)
	for i, t := range tables {
		if kind := catalogTables[t.Name]; kind != "" {
			tables[i].Rows = pruneRows(t.Rows, func(r Row) bool { return gone[versionOf(kind, r, "version").LeftOut] })
		}
	}
	return leftOutNames(bad), nil
}

// keepHeads takes out the heads whose version in use is bad, returns what they
// were of, and lets no head offer a bad version.
func keepHeads(tables []Table, bad map[catalogVersion]bool) map[LeftOut]bool {
	gone := map[LeftOut]bool{}
	for i, t := range tables {
		if t.Name != "catalog_heads" {
			continue
		}
		tables[i].Rows = pruneRows(t.Rows, func(r Row) bool {
			kind, _ := r["kind"].(string)
			if bad[versionOf(kind, r, "waiting_version")] {
				r["waiting_version"] = json.Number("0")
			}
			use := versionOf(kind, r, "use_version")
			if bad[use] {
				gone[use.LeftOut] = true
			}
			return bad[use]
		})
	}
	return gone
}

func versionOf(kind string, r Row, column string) catalogVersion {
	name, _ := r["name"].(string)
	return catalogVersion{LeftOut{kind, name}, rowInt(r[column])}
}

func usableDefinition(kind string, r Row) bool {
	name, _ := r["name"].(string)
	raw, _ := r["definition"].(string)
	if rowInt(r["version"]) < 1 {
		return false
	}
	if kind == "block" {
		return template.CheckStoredBlock(name, json.RawMessage(raw)) == nil
	}
	d, _, err := template.OpenStored(json.RawMessage(raw))
	return err == nil && d.Name == name
}

// leftOutNames are the names in order, once each, short enough to show.
func leftOutNames(bad map[catalogVersion]bool) []LeftOut {
	seen := map[LeftOut]bool{}
	var out []LeftOut
	for v := range bad {
		shown := []rune(kernel.CleanName(v.Name))
		v.Name = string(shown[:min(len(shown), maxLeftOutName)])
		if !seen[v.LeftOut] {
			seen[v.LeftOut] = true
			out = append(out, v.LeftOut)
		}
	}
	slices.SortFunc(out, func(a, b LeftOut) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name))
	})
	return out[:min(len(out), maxLeftOut)]
}
