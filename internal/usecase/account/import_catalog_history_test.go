package account_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit"
)

func TestImportAfterChoosingAnAgentsLastProposal(t *testing.T) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	for version := 1; version <= 51; version++ {
		source := "owner"
		if version == 50 {
			source = "agent"
		}
		text := fmt.Sprintf(`{"name":"week-card","fields":[],"html":"Week %d","sample":{}}`, version)
		out, err := src.Catalog.Make(ctx, owner, source, []byte(text))
		must(t, err)
		if out.Version != version {
			t.Fatalf("saved version %d, want %d", out.Version, version)
		}
		if version == 50 {
			must(t, src.Catalog.Change(ctx, owner, "block", "week-card", "use", version))
		}
	}
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	dst, dest, left := importCatalog(t, buf.Bytes())
	h, err := dst.Store.Catalog().Head(ctx, dest, "block", "week-card")
	must(t, err)
	rows, err := dst.Store.Catalog().Versions(ctx, dest, "block", "week-card")
	must(t, err)
	if len(left) != 0 || h.Use != 51 || len(rows) != 51 {
		t.Fatalf("left out %v, head %+v, %d versions", left, h, len(rows))
	}
	for _, row := range rows {
		if !row.Chosen() {
			t.Errorf("version %d lost its selection", row.Version)
		}
	}
}
