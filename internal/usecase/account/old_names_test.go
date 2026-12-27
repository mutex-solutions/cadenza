package account_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestAccountMovesOldFileNames(t *testing.T) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	ref := src.Upload("plan.png", media.TypePNG, []byte("pixels"))
	must(t, src.Files.Confirm(ctx, owner, []media.FileRef{ref}))
	ref.Name = "plan\n\u202e.png"
	d := &library.Draft{ID: "d_old", Owner: owner, Title: "Plan", Files: []media.FileRef{ref}, CreatedAt: src.Clock.Now(), UpdatedAt: src.Clock.Now(), Revision: 1}
	must(t, src.Store.Library().CreateDraft(ctx, d))
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	if !bytes.Contains(zipEntry(t, buf.Bytes(), "tables/drafts.jsonl"), []byte("plan__.png")) {
		t.Error("export kept the old draft name")
	}
	// A ZIP written before the rule has the old name in both tables.
	old := editJSONL(t, buf.Bytes(), "files", func(r map[string]any) { r["name"] = ref.Name })
	old = editJSONL(t, old, "drafts", func(r map[string]any) { b, _ := json.Marshal(d.Files); r["files"] = string(b) })
	dst := testkit.New(t)
	who, _ := dst.Owner(t)
	must(t, importInto(t, dst, who, old))
	must(t, dst.Store.Archive().Export(ctx, who, func(table string, row account.Row) error {
		if table == "files" && row["name"] != "plan__.png" {
			t.Errorf("imported name %q", row["name"])
		}
		if table == "drafts" && !strings.Contains(row["files"].(string), "plan__.png") {
			t.Error("import kept the old draft name")
		}
		return nil
	}, func(account.Row) error { return nil }))
	if b, _ := dst.Blobs.Get(ref.SHA256); string(b) != "pixels" {
		t.Error("lost file")
	}
}
