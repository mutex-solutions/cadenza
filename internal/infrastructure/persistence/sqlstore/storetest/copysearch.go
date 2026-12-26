// A batch must find the same references as individual final checks, in one pass.

package storetest

import (
	"context"
	"database/sql"
	"maps"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

type copyReads struct {
	*sql.DB
	reads int
}

func (q *copyReads) QueryContext(c context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.Contains(query, "FROM copies") {
		q.reads++
	}
	return q.DB.QueryContext(c, query, args...)
}

// CopySearch compares batch and single-file checks across a concurrent save.
func CopySearch(t *testing.T, db *sql.DB, d sqlstore.Dialect) {
	c := t.Context()
	ids := []string{sha('a'), sha('b'), sha('c'), sha('d'), sha('e')}
	for _, id := range ids {
		_, err := db.ExecContext(c, `INSERT INTO files(owner_id,sha256,size,type,name,created_at) VALUES ('o',$1,1,'','',0)`, id)
		must(t, err)
	}
	before, err := sqlstore.FilesInContent(c, db, d, "o", ids)
	must(t, err)
	// A copy arrives after the initial search. It names one hash in a longer
	// run and one with an escape. The other account's copy does not count.
	text := `["0` + ids[0] + `0","\u0062` + ids[1][1:] + `","` + strings.ToUpper(ids[2]) + `"]`
	_, err = db.ExecContext(c, `INSERT INTO copies(id,owner_id,slug,audience,content,origin,sent_by,key_id,created_at,updated_at) VALUES
	('1','o','one','',$1,'','','',0,0), ('2','other','two','',$2,'','','',0,0),
	('3','o','three','',$3,'','','',0,0)`, text, ids[3], ids[4])
	must(t, err)
	want := map[string]bool{}
	for _, id := range ids {
		one, err := sqlstore.FilesInNewContent(c, db, d, "o", []string{id}, before)
		must(t, err)
		maps.Copy(want, one)
	}
	q := &copyReads{DB: db}
	got, err := sqlstore.FilesInNewContent(c, q, d, "o", ids, before)
	must(t, err)
	if !maps.Equal(got, want) || !got[ids[0]] || !got[ids[1]] || got[ids[3]] || !got[ids[4]] {
		t.Errorf("batch %v, individual checks %v", got, want)
	}
	if q.reads != 1 {
		t.Errorf("batch queried copies %d times, want one pass", q.reads)
	}
}
