package postgres

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A page and its counts of what other people opened to a person start at that
// person's own rows, and find the artifacts and their words by key.
func TestOriginalListsStartAtThePerson(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	openForTest(t, url)
	marks := regexp.MustCompile(`\$\d+`)
	f := library.Filter{Originals: true, Words: []string{"fix"}}
	page, _ := sqlstore.OriginalPageSQL(dialect, "o", library.PageQuery{Filter: f, Limit: 51})
	counts, _ := sqlstore.OriginalCountSQL(dialect, "o", f)
	for name, query := range map[string]string{"a page": strings.Replace(page, "LIMIT $", "LIMIT 51 -- $", 1), "the counts": counts} {
		got := planWithoutScans(t, url, marks.ReplaceAllString(query, "'x'"))
		if !strings.Contains(got, "share_people_person") || !strings.Contains(got, "search_parts_thread") || strings.Contains(got, "Seq Scan") {
			t.Errorf("%s doesn't start at the person's rows, or reads a whole table:\n%s", name, got)
		}
	}
}
