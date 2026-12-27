package store

import (
	"context"
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// templateBlocks is the column with the block versions a template was made
// with: {"day-card":1}, or nothing.
func templateBlocks(t *catalogdomain.Stored) string {
	if len(t.Blocks) == 0 {
		return ""
	}
	b, _ := json.Marshal(t.Blocks) // a map of numbers always encodes
	return string(b)
}

// readTemplateBlocks takes a column it can't read, as an import may bring, for
// one that names no versions.
func readTemplateBlocks(stored string) map[string]int {
	var blocks map[string]int
	if json.Unmarshal([]byte(stored), &blocks) != nil {
		return nil
	}
	return blocks
}

func (r *repo) TemplatesWithout(ctx context.Context, owner kernel.OwnerID, block string) ([]catalogdomain.Stored, error) {
	rows, err := r.q.TemplatesWithoutBlock(ctx, db.TemplatesWithoutBlockParams{OwnerID: string(owner), Uses: `%"block":"` + block + `"%`, Says: `%"` + block + `":%`})
	out := make([]catalogdomain.Stored, len(rows))
	for i, row := range rows {
		out[i] = catalogdomain.Stored{Owner: owner, Name: row.Name, Version: int(row.Version)}
	}
	return out, wrap(err, "find templates of a block")
}

func (r *repo) KeepBlocks(ctx context.Context, t *catalogdomain.Stored) error {
	return wrap(r.q.SetTemplateBlocks(ctx, db.SetTemplateBlocksParams{Blocks: templateBlocks(t), OwnerID: string(t.Owner), Name: t.Name, Version: int64(t.Version)}), "keep the blocks of a template")
}
