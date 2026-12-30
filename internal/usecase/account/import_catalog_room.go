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
	existing := map[LeftOut]bool{}
	for k := range stored {
		if k.Kind == "template" || k.Kind == "block" {
			name := LeftOut{k.Kind, k.Name}
			existing[name] = true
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
	return checkVersionRoom(ctx, r, owner, tables, stored, existing)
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

func checkVersionRoom(ctx context.Context, r Repo, owner kernel.OwnerID, tables []Table, stored map[StoredKey]bool, existing map[LeftOut]bool) error {
	chosen := map[LeftOut]int{}
	seen := map[catalogVersion]bool{}
	for table, kind := range catalogTables {
		for _, row := range rowsOf(tables, table) {
			v := versionOf(kind, row, "version")
			if seen[v] || stored[StoredKey{Kind: kind, Name: v.Name, Version: v.version}] {
				continue
			}
			seen[v] = true
			key := v.LeftOut
			if _, ok := chosen[key]; !ok && existing[key] {
				versions, err := r.Versions(ctx, owner, kind, v.Name)
				if err != nil {
					return err
				}
				chosen[key] = 0
				for _, prior := range versions {
					if prior.Chosen() {
						chosen[key]++
					}
				}
			}
			source, _ := row["source"].(string)
			entry := catalogdomain.Stored{Version: v.version, Source: source}
			if entry.Chosen() {
				chosen[key]++
			}
			if overVersionLimit(entry, chosen[key]) {
				return kernel.Invalid("keep at most %d versions", catalogdomain.MaxVersions)
			}
		}
	}
	return nil
}

// Version one always counts as chosen, so at most 49 unchosen proposals
// can stand beside the owner's 50 versions.
func overVersionLimit(v catalogdomain.Stored, chosen int) bool {
	if v.Source == catalogdomain.SourceAgent || v.Source == "agent-selected" {
		return v.Version > catalogdomain.MaxVersions || chosen > catalogdomain.MaxVersions
	}
	return chosen > catalogdomain.MaxVersions || v.Version > 2*catalogdomain.MaxVersions-1
}
