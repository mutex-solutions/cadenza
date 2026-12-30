package account

import (
	"context"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type catalogRoom struct {
	Repo
	heads    []catalogdomain.Head
	versions []catalogdomain.Stored
}

func (r catalogRoom) Usage(context.Context, kernel.OwnerID) (Usage, error) { return Usage{}, nil }
func (r catalogRoom) Stored(context.Context, kernel.OwnerID) (map[StoredKey]bool, error) {
	keys := map[StoredKey]bool{}
	for _, v := range r.versions {
		keys[StoredKey{Kind: "template", Name: "weekly", Version: v.Version}] = true
	}
	return keys, nil
}

func (r catalogRoom) Heads(context.Context, kernel.OwnerID) ([]catalogdomain.Head, error) {
	return r.heads, nil
}

func TestImportSharesCatalogRoomWithSavedNames(t *testing.T) {
	r := catalogRoom{}
	for i := range 200 {
		r.heads = append(r.heads, catalogdomain.Head{Kind: "block", Name: fmt.Sprintf("card-%d", i), Use: 1})
	}
	check := func(wantFull bool, tables ...Table) {
		t.Helper()
		err := new(Service).checkImportQuota(t.Context(), r, "o_1", tables)
		if wantFull && !kernel.Is(err, kernel.KindInvalid) || !wantFull && err != nil {
			t.Errorf("full = %t: %v", wantFull, err)
		}
	}
	extra := Table{Name: "catalog_heads", Rows: []Row{{"kind": "block", "name": "another", "use_version": 1}}}
	check(true, extra)
	check(false, Table{Name: "catalog_heads", Rows: []Row{{"kind": "block", "name": "card-1", "use_version": 1}}})
	r.heads[0].Deleted = 1
	check(false, extra)
	for i := range 800 {
		r.heads = append(r.heads, catalogdomain.Head{Kind: "block", Name: fmt.Sprintf("past-%d", i), Deleted: 1, Use: 1})
	}
	check(true, extra)
}

func TestImportSharesVersionRoomWithSavedVersions(t *testing.T) {
	r := catalogRoom{heads: []catalogdomain.Head{{Kind: "template", Name: "weekly", Use: 1}}}
	for i := range 99 {
		r.versions = append(r.versions, catalogdomain.Stored{Version: i + 1, Source: "owner"})
	}
	check := func(source string, version int, wantFull bool) {
		t.Helper()
		table := Table{Name: "templates", Rows: []Row{{"name": "weekly", "version": version, "source": source}}}
		err := new(Service).checkImportQuota(t.Context(), r, "o_1", []Table{table})
		if wantFull && !kernel.Is(err, kernel.KindInvalid) || !wantFull && err != nil {
			t.Errorf("%s version %d, full = %t: %v", source, version, wantFull, err)
		}
	}
	for _, source := range []string{"owner", "agent", "agent-selected"} {
		check(source, 100, false)
		check(source, 200, false)
		check(source, 201, true)
	}
	r.versions = append(r.versions, catalogdomain.Stored{Version: 100, Source: "agent"})
	check("owner", 100, false)
	check("owner", 101, true)
	check("agent", 101, true)
}

func TestImportCountsDistinctProposalsPerName(t *testing.T) {
	table := Table{Name: "blocks"}
	for i := range 100 {
		table.Rows = append(table.Rows, Row{"name": "card", "version": i + 1, "source": "agent"})
	}
	table.Rows = append(table.Rows, table.Rows[0], Row{"name": "other", "version": 1})
	check := func() error { return new(Service).checkImportQuota(t.Context(), catalogRoom{}, "o_1", []Table{table}) }
	if err := check(); err != nil {
		t.Fatal(err)
	}
	table.Rows = append(table.Rows, Row{"name": "card", "version": 101, "source": "agent"})
	if err := check(); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("101 proposals: %v", err)
	}
}
