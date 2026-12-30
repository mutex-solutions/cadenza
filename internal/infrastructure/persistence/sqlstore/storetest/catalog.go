package storetest

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
)

func testCatalog(t *testing.T, s Store) {
	haveAccount(s, owner)
	c := s.Catalog()
	head := catalogdomain.Head{Kind: "block", Name: "card", Use: 1, Waiting: 2, Created: t0.UnixMilli()}
	must(t, c.Change(ctx, owner, func(w catalogdomain.Writer) error {
		if err := w.CreateBlock(ctx, &catalogdomain.Stored{Owner: owner, Name: "card", Version: 1, Source: "owner", Definition: json.RawMessage(`{}`), CreatedAt: t0}); err != nil {
			return err
		}
		return w.PutHead(ctx, owner, head)
	}))
	got, e := c.Head(ctx, owner, "block", "card")
	must(t, e)
	if got != head {
		t.Fatal(got)
	}
	block, e := c.GetBlock(ctx, owner, "card", 1)
	must(t, e)
	if block.Name != "card" || block.Version != 1 {
		t.Fatal(block)
	}
	_, e = c.GetBlock(ctx, "other", "card", 1)
	wantNotFound(t, e)
	versions, e := c.Versions(ctx, owner, "block", "card")
	must(t, e)
	if len(versions) != 1 || versions[0].Version != 1 {
		t.Fatal(versions)
	}
	testBlockSelection(t, c, head)
	heads, e := c.Heads(ctx, "other")
	must(t, e)
	if len(heads) != 0 {
		t.Fatal(heads)
	}
	_, err := c.LatestTemplate(ctx, owner, "db-migration")
	wantNotFound(t, err)
	for v := 1; v <= 2; v++ {
		must(t, c.CreateTemplate(ctx, &catalogdomain.Stored{Owner: owner, Name: "db-migration", Version: v, Source: catalogdomain.SourceAgent,
			Definition: json.RawMessage(`{"v":` + string(rune('0'+v)) + `}`), CreatedAt: t0}))
	}
	must(t, c.CreateTemplate(ctx, &catalogdomain.Stored{Owner: owner, Name: "api-change", Version: 1, Source: catalogdomain.SourceOwner,
		Definition: json.RawMessage(`{}`), CreatedAt: t0}))
	if err := c.CreateTemplate(ctx, &catalogdomain.Stored{Owner: owner, Name: "api-change", Version: 1, Definition: json.RawMessage(`{}`), CreatedAt: t0}); err == nil {
		t.Fatal("versions are immutable: duplicate must fail")
	}
	latest, err := c.LatestTemplate(ctx, owner, "db-migration")
	must(t, err)
	v1, err := c.GetTemplate(ctx, owner, "db-migration", 1)
	must(t, err)
	if latest.Version != 2 || string(v1.Definition) != `{"v":1}` {
		t.Fatalf("latest %+v v1 %+v", latest, v1)
	}
	testTemplateVersions(t, c)

	all, err := c.ListLatestTemplates(ctx, owner)
	must(t, err)
	if len(all) != 2 || all[0].Name != "api-change" || all[1].Version != 2 {
		t.Fatalf("ListLatestTemplates: %+v", all)
	}
	testStartTemplate(t, c)
	testCatalogUses(t, s)
	testTemplateBlocks(t, c)
}

func testTemplateBlocks(t *testing.T, c catalogdomain.Repo) {
	definition := json.RawMessage(`{"slots":[{"name":"a","block":"day-card"},{"name":"b","block":"week-card"}]}`)
	first := &catalogdomain.Stored{Owner: owner, Name: "week-report", Version: 1, Source: "agent", Definition: definition, CreatedAt: t0, Blocks: map[string]int{"day-card": 2, "week-card": 13}}
	second := &catalogdomain.Stored{Owner: owner, Name: "week-report", Version: 2, Source: "owner", Definition: definition, CreatedAt: t0}
	must(t, c.Change(ctx, owner, func(w catalogdomain.Writer) error {
		if _, err := w.StartTemplate(ctx, first); err != nil {
			return err
		}
		if err := w.CreateTemplate(ctx, second); err != nil {
			return err
		}
		for _, block := range []string{"day-card", "card"} {
			rows, err := w.TemplatesWithout(ctx, owner, block)
			if err != nil {
				return err
			}
			if want := block == "day-card"; want != (len(rows) == 1 && rows[0].Name == "week-report" && rows[0].Version == 2) {
				t.Errorf("templates that don't say their %s: %+v", block, rows)
			}
		}
		second.Blocks = map[string]int{"day-card": 1}
		return w.KeepBlocks(ctx, second)
	}))
	for _, want := range []*catalogdomain.Stored{first, second} {
		got, err := c.GetTemplate(ctx, owner, want.Name, want.Version)
		must(t, err)
		if !reflect.DeepEqual(got.Blocks, want.Blocks) || got.Source != want.Source || string(got.Definition) != string(want.Definition) {
			t.Errorf("version %d: %+v, want %+v", want.Version, got, want)
		}
	}
	must(t, c.Change(ctx, owner, func(w catalogdomain.Writer) error {
		for block, want := range map[string]int{"day-card": 0, "week-card": 1} {
			rows, err := w.TemplatesWithout(ctx, owner, block)
			if err != nil {
				return err
			}
			if len(rows) != want {
				t.Errorf("templates that still don't say their %s: %+v", block, rows)
			}
		}
		return nil
	}))
}

// testArchiveImportsTemplatesWithoutBlocks: an export of an older server
// doesn't say which block versions a template was made with.
func testArchiveImportsTemplatesWithoutBlocks(t *testing.T, s Store) {
	must(t, s.Catalog().CreateTemplate(ctx, &catalogdomain.Stored{Owner: owner, Name: "day-report", Version: 1, Source: "agent",
		Definition: json.RawMessage(`{"slots":[{"name":"a","block":"day-card"}]}`), CreatedAt: t0, Blocks: map[string]int{"day-card": 1}}))
	rows := export(t, s, owner)
	if _, ok := rows["templates"][0]["blocks"]; !ok || rows["templates"][0]["source"] != "agent" {
		t.Fatalf("the export doesn't carry the blocks apart from the source: %v", rows["templates"][0])
	}
	delete(rows["templates"][0], "blocks")
	must(t, s.Archive().ImportRows(ctx, mover, nil, tablesOf(rows)))
	got, err := s.Catalog().GetTemplate(ctx, mover, "day-report", 1)
	must(t, err)
	if got.Source != "agent" || len(got.Blocks) != 0 {
		t.Fatalf("imported %+v", got)
	}
}

func testStartTemplate(t *testing.T, c catalogdomain.Repo) {
	row := &catalogdomain.Stored{Owner: owner, Version: 1, Name: "daily-card", Source: "agent", Definition: json.RawMessage(`{"day":"today"}`), CreatedAt: t0}
	must(t, c.Change(ctx, owner, func(w catalogdomain.Writer) error {
		started, err := w.StartTemplate(ctx, row)
		if !started {
			t.Error("new template was not selected")
		}
		return err
	}))
	h, err := c.Head(ctx, owner, "template", row.Name)
	must(t, err)
	stored, err := c.GetTemplate(ctx, owner, row.Name, h.Use)
	must(t, err)
	if h.Use != 1 || h.Created != t0.UnixMilli() || stored.Source != row.Source || string(stored.Definition) != string(row.Definition) {
		t.Fatalf("first template: %+v %+v", h, stored)
	}
	row.Name = "db-migration" // versions without a head
	must(t, c.Change(ctx, owner, func(w catalogdomain.Writer) error {
		started, err := w.StartTemplate(ctx, row)
		if started {
			t.Error("replaced an earlier template")
		}
		return err
	}))
	_, err = c.Head(ctx, owner, "template", row.Name)
	wantNotFound(t, err)
}

// The versions of a template are listed without their definitions.
func testTemplateVersions(t *testing.T, c catalogdomain.Repo) {
	t.Helper()
	versions, err := c.Versions(ctx, owner, "template", "db-migration")
	must(t, err)
	if len(versions) != 2 || versions[0].Version != 2 || versions[1].Version != 1 {
		t.Fatalf("the versions of a template: %+v", versions)
	}
	if v := versions[1]; v.Source != catalogdomain.SourceAgent || !v.CreatedAt.Equal(t0) || v.Definition != nil {
		t.Fatalf("the first version of a template: %+v", v)
	}
}

func testBlockSelection(t *testing.T, c catalogdomain.Repo, head catalogdomain.Head) {
	must(t, c.Change(ctx, owner, func(w catalogdomain.Writer) error {
		if err := w.CreateBlock(ctx, &catalogdomain.Stored{Owner: owner, Name: "card", Version: 2, Source: "agent", Definition: json.RawMessage(`{}`), CreatedAt: t0}); err != nil {
			return err
		}
		head.Use, head.Waiting = 2, 0
		if err := w.PutHead(ctx, owner, head); err != nil {
			return err
		}
		head.Use = 1
		return w.PutHead(ctx, owner, head)
	}))
	block, e := c.GetBlock(ctx, owner, "card", 2)
	must(t, e)
	versions, e := c.Versions(ctx, owner, "block", "card")
	must(t, e)
	if !block.Selected || block.Source != "agent" || len(versions) != 2 || versions[0].Definition != nil || versions[0].Source != "agent" {
		t.Fatalf("block %+v, history %+v", block, versions)
	}
}
