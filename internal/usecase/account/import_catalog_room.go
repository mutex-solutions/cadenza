package account

import (
	"context"
	"maps"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// checkCatalogRoom counts the union the store writes: existing rows win,
// then the first row for each key. Older exports have versions but no heads.
func checkCatalogRoom(ctx context.Context, r Repo, owner kernel.OwnerID, tables []Table, stored map[StoredKey]bool) error {
	heads, err := r.Heads(ctx, owner)
	if err != nil {
		return err
	}
	names := catalogNames{map[LeftOut]bool{}, map[string]int{}, map[string]int{}}
	for _, h := range heads {
		names.add(LeftOut{h.Kind, h.Name}, h.Deleted != 0)
	}
	versions := map[LeftOut]int{}
	for k := range stored {
		if k.Kind == "template" || k.Kind == "block" {
			name := LeftOut{k.Kind, k.Name}
			versions[name]++
			names.add(name, false)
		}
	}
	beforeActive, beforeAll := maps.Clone(names.active), maps.Clone(names.all)
	for _, row := range rowsOf(tables, "catalog_heads") {
		kind, _ := row["kind"].(string)
		name, _ := row["name"].(string)
		names.add(LeftOut{kind, name}, rowInt(row["deleted_at"]) != 0)
	}
	for table, kind := range catalogTables {
		for _, row := range rowsOf(tables, table) {
			name, _ := row["name"].(string)
			names.add(LeftOut{kind, name}, false)
		}
		if names.active[kind] > max(catalogdomain.MaxNames, beforeActive[kind]) {
			return kernel.Invalid("keep at most %d names of each kind", catalogdomain.MaxNames)
		}
		if names.all[kind] > max(catalogdomain.MaxNamesEver, beforeAll[kind]) {
			return kernel.Invalid("an account can have %d names of each kind, with the ones removed", catalogdomain.MaxNamesEver)
		}
	}
	return checkVersionRoom(tables, stored, versions)
}

type catalogNames struct {
	seen        map[LeftOut]bool
	active, all map[string]int
}

func (n catalogNames) add(k LeftOut, deleted bool) {
	if n.seen[k] {
		return
	}
	n.seen[k] = true
	if k.Kind == "block" && template.Block(k.Name).Valid() {
		return
	}
	if _, builtin := template.Builtin(k.Name); k.Kind == "template" && builtin {
		return
	}
	n.all[k.Kind]++
	if !deleted {
		n.active[k.Kind]++
	}
}

// A saved history can include proposals as well as the owner's versions.
// Count every distinct version, even if it was never in use.
func checkVersionRoom(tables []Table, stored map[StoredKey]bool, versions map[LeftOut]int) error {
	const maxImportedVersions = 100
	const maxVersionNumber = 200
	seen := map[catalogVersion]bool{}
	for table, kind := range catalogTables {
		for _, row := range rowsOf(tables, table) {
			v := versionOf(kind, row, "version")
			if seen[v] || stored[StoredKey{Kind: kind, Name: v.Name, Version: v.version}] {
				continue
			}
			seen[v] = true
			versions[v.LeftOut]++
			if versions[v.LeftOut] > maxImportedVersions {
				return kernel.Invalid("keep at most %d versions", maxImportedVersions)
			}
			if v.version > maxVersionNumber {
				return kernel.Invalid("version numbers can be at most %d", maxVersionNumber)
			}
		}
	}
	return nil
}
