package sqlstore

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/sqlwatch"
)

func TestSQLiteReadsTheListOfStepsOncePerStart(t *testing.T) {
	reads := 0
	watch := sqlwatch.Watch{Observe: func(_ context.Context, query string, _ time.Time) {
		if strings.Contains(strings.ToLower(query), "from schema_migrations") {
			reads++
		}
	}}
	d, err := OpenDB("sqlite", ":memory:", watch.Wrap)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetMaxOpenConns(1)
	for _, last := range []int64{2, 4, 4} {
		reads = 0
		if err := MigrateTo(t.Context(), d, "sqlite", last); err != nil {
			t.Fatal(err)
		}
		if reads != 1 {
			t.Errorf("migrating to %d read the list %d times, want once", last, reads)
		}
	}
}
