package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestCopyReadersPageUsesIndexOrder(t *testing.T) {
	query := storetest.NamedQuery(t, "copylinks.sql", "ListCopyReaders", "101")
	plan := planOf(t, openMemory(t), query)
	if strings.Contains(plan, "TEMP B-TREE") {
		t.Errorf("reader page sorts the recipients again:\n%s", plan)
	}
}

func TestCopySearch(t *testing.T) { storetest.CopySearch(t, openMemory(t).p.Write, dialect) }
