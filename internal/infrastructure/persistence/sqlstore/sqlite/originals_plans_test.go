package sqlite

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The lists of what other people opened to a person start at that person's
// own rows and find everything else by its key: they never go through the
// artifacts, comments or search words of the whole server.
func TestOriginalListsStartAtThePerson(t *testing.T) {
	s := openMemory(t)
	f := library.Filter{Originals: true, Starred: true, Words: []string{"fix", "login"}}
	plans := map[string]string{}
	plan := func(name, query string, args []any) { plans[name] = planOf(t, s, query, args...) }
	q, args := sqlstore.OriginalPageSQL(dialect, "o", library.PageQuery{Filter: f, After: &library.Cursor{UpdatedAt: 1, ID: "t"}, Limit: 51})
	plan("a page", q, args)
	q, args = sqlstore.OriginalCountSQL(dialect, "o", f)
	plan("the counts", q, args)
	q, args = sqlstore.OriginalAgentsSQL(dialect, "o")
	plan("the agents", q, args)
	q, args = sqlstore.SharedOriginalsSQL(dialect, "o", "o_2", time.UnixMilli(1), 1000)
	plan("shared with you", q, args)
	for name, got := range plans {
		if !strings.Contains(got, "SEARCH sp USING INDEX share_people_person (person_id=?)") {
			t.Errorf("%s doesn't start at the person's rows:\n%s", name, got)
		}
		if strings.Contains(got, "SCAN ") {
			t.Errorf("%s reads a whole table:\n%s", name, got)
		}
	}
}
