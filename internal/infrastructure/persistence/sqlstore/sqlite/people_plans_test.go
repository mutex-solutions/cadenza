package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// Reads of what people share go by the person, never through everybody's
// blocks or everybody's old handles.
func TestSharingReadsDontVisitEverybody(t *testing.T) {
	s := openMemory(t)
	for name, want := range map[string]string{
		"ListBlockers":    "SEARCH b USING INDEX share_blocks_person (person_id=?)",
		"KnownOldHandles": "SEARCH o USING INDEX share_old_handles_owner (owner_id=?)",
	} {
		if plan := planOf(t, s, storetest.NamedQuery(t, "sharing.sql", name, "'x'")); !strings.Contains(plan, want) {
			t.Errorf("%s: want %q in the plan:\n%s", name, want, plan)
		}
	}
}
