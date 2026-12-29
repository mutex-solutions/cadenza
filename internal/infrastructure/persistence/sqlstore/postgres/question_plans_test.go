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
	got := planWithoutScans(t, url, storetest.NamedQuery(t, "library.sql", "CountOpenQuestionsOfSession", "'x'"))
	if !strings.Contains(got, "questions_session") {
		t.Fatalf("the count does not use questions_session:\n%s", got)
	}
}

// The reply that stands for a send is found among those of that send, not
// among all the artifact ever had.
func TestTheRepliesOfASendAreFoundByTheirIndex(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	openForTest(t, url)
	got := planWithoutScans(t, url, storetest.NamedQuery(t, "library.sql", "SendSpeaker", "'x'"))
	if !strings.Contains(got, "replies_send") {
		t.Fatalf("the reply is not found by replies_send:\n%s", got)
	}
}

// planWithoutScans is how Postgres would run query when it may not read a
// whole table.
func planWithoutScans(t *testing.T, url, query string) string {
	t.Helper()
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
	// serves the query once there are rows.
	if _, err := conn.ExecContext(t.Context(), `SET enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	rows, err := conn.QueryContext(t.Context(), "EXPLAIN "+query)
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
	return strings.Join(plan, "\n")
}
