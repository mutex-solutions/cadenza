package postgres

import (
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// The questions of a session that still wait are counted on every ask: from
// the index that holds only those, not from every question the session or
// the owner ever had.
func TestOpenQuestionsOfASessionAreCountedFromTheirIndex(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	openForTest(t, url)
	db, err := openDB(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// An empty table is cheapest to read whole; the question is which index
	// serves the count once there are rows.
	if _, err := conn.ExecContext(t.Context(), `SET enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	rows, err := conn.QueryContext(t.Context(), "EXPLAIN "+storetest.NamedQuery(t, "library.sql", "CountOpenQuestionsOfSession", "'x'"))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(plan, "\n"); !strings.Contains(got, "questions_open_session") {
		t.Fatalf("the count does not use questions_open_session:\n%s", got)
	}
}
