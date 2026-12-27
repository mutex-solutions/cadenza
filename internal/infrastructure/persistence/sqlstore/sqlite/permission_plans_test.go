// An artifact lookup should not read every policy or grant of its owner.
package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestSingleArtifactIndexes(t *testing.T) {
	s := openMemory(t)
	for name, want := range map[string]int{"PolicyRows": 2, "ListGrants": 1} {
		plan := planOf(t, s, storetest.NamedQuery(t, "permission.sql", name, "'x'"))
		if got := strings.Count(plan, "(owner_id=? AND artifact_id=?"); got < want {
			t.Errorf("%s: %d owner and artifact lookups, want %d:\n%s", name, got, want, plan)
		}
	}
}

func TestMachineSessionSet(t *testing.T) {
	s := openMemory(t)
	for _, name := range []string{"MachineArtifacts", "MachineGrants", "DeleteMachineGrants"} {
		plan := planOf(t, s, storetest.NamedQuery(t, "permission.sql", name, "'x'"))
		if strings.Contains(plan, "CORRELATED LIST") {
			t.Errorf("%s: session list depends on the grant:\n%s", name, plan)
		}
	}
}
