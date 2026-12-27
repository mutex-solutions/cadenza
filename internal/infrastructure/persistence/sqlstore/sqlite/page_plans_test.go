// A page starts at its cursor, even among rows with the same time.
package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestLibrarySeek(t *testing.T) {
	q, args := sqlstore.LibraryPageSQL(dialect, "o", library.PageQuery{After: &library.Cursor{UpdatedAt: 100, ID: "t"}, Limit: 50})
	plan := planOf(t, openMemory(t), q, args...)
	if !strings.Contains(plan, "(updated_at,id)<(?,?)") {
		t.Errorf("page did not seek to both cursor fields:\n%s", plan)
	}
}

func TestLibraryStarProbes(t *testing.T) {
	s := openMemory(t)
	for _, after := range []*library.Cursor{nil, {UpdatedAt: 100, ID: "t"}} {
		q, args := sqlstore.LibraryPageSQL(dialect, "o", library.PageQuery{After: after, Limit: 50})
		plan := planOf(t, s, q, args...)
		if !strings.Contains(plan, "sqlite_autoindex_stars_1 (owner_id=? AND artifact_id=?)") {
			t.Errorf("star lookup was not per artifact:\n%s", plan)
		}
	}
}

func TestDraftSeek(t *testing.T) {
	s := openMemory(t)
	if _, err := s.p.ExecContext(t.Context(), `CREATE INDEX due_drafts ON drafts(updated_at,id,owner_id) WHERE live AND revision <> kept_revision`); err != nil {
		t.Fatal(err)
	}
	plan := planOf(t, s, storetest.NamedQuery(t, "artifacts.sql", "ListDraftsToKeep", "1"))
	if !strings.Contains(plan, "(updated_at,id,owner_id)>(?,?,?)") || strings.Contains(plan, "TEMP B-TREE") {
		t.Errorf("drafts did not seek to all cursor fields:\n%s", plan)
	}
}
