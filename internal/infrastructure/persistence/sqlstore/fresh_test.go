package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
)

type noSearchLookup struct{ Execer }

func (noSearchLookup) QueryContext(_ context.Context, query string, _ ...any) (*sql.Rows, error) {
	return nil, fmt.Errorf("unexpected lookup: %s", query)
}

func TestSearchSkipsLockForOwnInsert(t *testing.T) {
	ctx := t.Context()
	tx := NewDocsOnce(noSearchLookup{}, Postgres)
	if err := NewThread(ctx, tx, Postgres, "t_1"); err != nil {
		t.Fatal(err)
	}
	if indexed, err := isIndexed(ctx, tx, Postgres, "o_1", "t_1"); !indexed || err != nil {
		t.Fatalf("new artifact: indexed %v, error %v", indexed, err)
	}
}
