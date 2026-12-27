package storetest

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
)

func testCatalog(t *testing.T, s Store) {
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
	_, e = c.Threads(ctx, owner, "card")
	must(t, e)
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
	all, err := c.ListLatestTemplates(ctx, owner)
	must(t, err)
	if len(all) != 2 || all[0].Name != "api-change" || all[1].Version != 2 {
		t.Fatalf("ListLatestTemplates: %+v", all)
	}
	testStartTemplate(t, c)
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
