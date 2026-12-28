package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// What an agent lists is found by an index that has no private artifacts in
// it, or by what is open to the agent, never by going through all there are.
func TestAgentReadsPassPrivateArtifactsBy(t *testing.T) {
	s := openMemory(t)
	v := permissiondomain.Viewer{Owner: "o", SessionID: "s", MachineID: "m"}
	plan := func(query string, args []any) string { return planOf(t, s, query, args...) }
	list := plan(sqlstore.AgentListSQL(dialect, v, 200))
	updates := plan(sqlstore.AgentUpdatesSQL(dialect, v, 50))
	for _, c := range []struct{ name, plan, want string }{
		{"the list", list, "threads_agents_page (owner_id=?)"},
		{"what a rule opens to the computer", list, "artifact_access_machine (owner_id=? AND machine_id=?)"},
		{"the updates, from what the session read", updates, "SEARCH r USING "},
		{"the inbox's first read", plan(sqlstore.InboxStateSQL(dialect, v)), "SEARCH r USING "},
		{"the artifacts to continue", plan(sqlstore.ContinuableSQL(dialect, v, 100)), "(session_id=?"},
		{"the artifacts with a file", plan(sqlstore.FileThreadsSQL(dialect, v, "x", "", 100)), "SEARCH f USING "},
	} {
		if !strings.Contains(c.plan, c.want) || strings.Contains(c.plan, "SCAN t\n") || strings.Contains(c.plan, "SEARCH t USING INDEX threads_owner") {
			t.Errorf("%s: want %q and no walk through the artifacts:\n%s", c.name, c.want, c.plan)
		}
	}
}
