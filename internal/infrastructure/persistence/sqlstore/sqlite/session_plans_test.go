// The live sessions of one owner are read from the index by owner and last
// use, not by going through every live session on the server; one session is
// still read by its id.

package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestSessionReadsUseTheirIndex(t *testing.T) {
	s := openMemory(t)
	active, activeArgs := sqlstore.ActiveSessionsSQL(dialect, "o", 5, permissiondomain.ReaderSet{All: true})
	left, leftArgs := sqlstore.LeftUnreadSQL(dialect, "o", "m", "s", 100)
	const used = "SEARCH s USING INDEX agent_sessions_used (owner_id=? AND last_used_at>?)"
	const byID = "SEARCH s USING INDEX sqlite_autoindex_agent_sessions_1 (id=?)"
	for _, c := range []struct {
		name, plan, want string
	}{
		{"the sessions that can edit", planOf(t, s, storetest.NamedQuery(t, "permission.sql", "ListLiveSessions", "'x'")), used},
		{"the readers of an artifact", planOf(t, s, active, activeArgs...), used},
		{"one live session", planOf(t, s, storetest.NamedQuery(t, "permission.sql", "LiveSessionMachine", "'x'")), byID},
		{"what waits for another session, asked by every empty inbox", planOf(t, s, left, leftArgs...),
			"SEARCH r USING INDEX replies_unread (thread_id=? AND session_id=?)"},
		{"the artifacts that empty inbox looks through", planOf(t, s, left, leftArgs...), "SEARCH t USING INDEX threads_owner_machine (owner_id=? AND machine_id=?)"},
		{"who asked again since", planOf(t, s, storetest.NamedQuery(t, "questions.sql", "AskedSince", "'x'")), "SEARCH s USING INDEX agent_sessions_agent (machine_id=? AND agent=?)\nSEARCH q USING INDEX questions_session (session_id=?)"},
		{"one session counted", planOf(t, s, storetest.NamedQuery(t, "permission.sql", "CountLiveSessions", "'x'")), byID},
	} {
		if !strings.Contains(c.plan, c.want) {
			t.Errorf("%s: the plan is\n%s\nwant %s", c.name, c.plan, c.want)
		}
	}
}
