// Reads of questions go by id, artifact or session, never through all of
// the owner's questions.

package sqlite

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// planOf is how SQLite would run query: the steps of its plan, one a line.
func planOf(t *testing.T, s *Store, query string, args ...any) string {
	t.Helper()
	rows, err := s.p.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var steps []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		steps = append(steps, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(steps, "\n")
}

func TestQuestionReadsUseTheirNarrowIndex(t *testing.T) {
	s := openMemory(t)
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t", "u"}
	inbox, inboxArgs := sqlstore.InboxQuestionsSQL(dialect, "o", ids)
	facts := []any{"o"}
	for _, id := range ids {
		facts = append(facts, id)
	}
	facts = append(facts, time.Now().UnixMilli())
	made, madeArgs := sqlstore.MadeBySQL(dialect, "o", "s", 5, ids)
	waited := planOf(t, s, strings.Replace(storetest.NamedQuery(t, "library.sql", "WaitedAnswer", "'x'"), "sqlc.embed(r)", "r.*", 1))
	for _, c := range []struct {
		name, plan, want string
	}{
		{"the open questions of a session, counted on every ask",
			planOf(t, s, storetest.NamedQuery(t, "library.sql", "CountOpenQuestionsOfSession", "'x'")), "USING INDEX questions_session (session_id=? AND status=?)"},
		{"the questions an inbox page answers", planOf(t, s, inbox, inboxArgs...), "SEARCH q USING INDEX sqlite_autoindex_questions_1 (id=?)"},
		{"the open questions of a library page's rows", planOf(t, s, store.RowFactsSQL(dialect, len(ids), 0), facts...), "SEARCH q USING INDEX questions_thread (thread_id=?)"},
		{"the artifacts of an inbox page", planOf(t, s, made, madeArgs...), "SEARCH t USING INDEX sqlite_autoindex_threads_1 (id=?)"},
		{"the answer a wait gives", waited, "SEARCH r USING INDEX replies_question (question_id=?)"},
		{"the first answer to a waited question", waited, "SEARCH f USING INDEX replies_question (question_id=?)"},
		{"the artifact of a waited question", waited, "SEARCH t USING INDEX sqlite_autoindex_threads_1 (id=?)"},
		{"the session a waited answer is for", waited, "SEARCH s USING INDEX sqlite_autoindex_agent_sessions_1 (id=?)"},
		{"the computer of that session", waited, "SEARCH m USING INDEX sqlite_autoindex_machines_1 (id=?)"},
		{"the questions of a post", planOf(t, s, storetest.NamedQuery(t, "questions.sql", "ListPostQuestions", "'x'")), "questions_post (post_id=?)"},
		{"the reply that stands for a send", planOf(t, s, storetest.NamedQuery(t, "library.sql", "SendSpeaker", "'x'")), "USING INDEX replies_send (thread_id=? AND send_id=?)"},
	} {
		if !strings.Contains(c.plan, c.want) {
			t.Errorf("%s: want %q in the plan:\n%s", c.name, c.want, c.plan)
		}
	}
}
