package harness

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// planNode is a step of a plan PostgreSQL ran, with what it read.
type planNode struct {
	Type     string     `json:"Node Type"`
	Relation string     `json:"Relation Name"`
	Index    string     `json:"Index Name"`
	Rows     float64    `json:"Actual Rows"`
	Removed  float64    `json:"Rows Removed by Filter"`
	Loops    float64    `json:"Actual Loops"`
	Plans    []planNode `json:"Plans"`
}

// read is how many rows of tables and indexes the step and those below read.
func (n planNode) read(t *testing.T) float64 {
	sum := 0.0
	if strings.Contains(n.Type, "Scan") && n.Type != "Subquery Scan" {
		sum = (n.Rows + n.Removed) * n.Loops
		if sum > 200 {
			t.Logf("    %.0f rows: %s of %s %s", sum, n.Type, n.Relation, n.Index)
		}
	}
	for _, p := range n.Plans {
		sum += p.read(t)
	}
	return sum
}

func (m *manyWorld) rowsRead(query string, args []any) float64 {
	m.t.Helper()
	var plan string
	if err := m.db.QueryRowContext(m.t.Context(), "EXPLAIN (ANALYZE, FORMAT JSON) "+query, args...).Scan(&plan); err != nil {
		m.t.Fatalf("%v\n%s", err, query)
	}
	var out []struct{ Plan planNode }
	if err := json.Unmarshal([]byte(plan), &out); err != nil {
		m.t.Fatal(err)
	}
	return out[0].Plan.read(m.t)
}

// What an agent's calls ask the database for reads not one row more for the
// private notes beside it. PostgreSQL counts them; it also chooses its plan by
// how many rows there are, so a plan that reads them all shows here.
func TestPrivateNotesAreNotRead(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		if eng.Name != "postgres" {
			continue
		}
		m := openMany(t, eng)
		v := permissiondomain.Viewer{SessionID: m.id, MachineID: m.one(`SELECT machine_id FROM agent_sessions WHERE id = '` + m.id + `'`),
			Owner: kernel.OwnerID(m.one(`SELECT owner_id FROM agent_sessions WHERE id = '` + m.id + `'`))}
		queries := map[string]func() (string, []any){
			"list":        func() (string, []any) { return sqlstore.AgentListSQL(sqlstore.Postgres, v, 200) },
			"artifacts":   func() (string, []any) { return sqlstore.ContinuableSQL(sqlstore.Postgres, v, 100) },
			"inbox state": func() (string, []any) { return sqlstore.InboxStateSQL(sqlstore.Postgres, v) },
			"updates":     func() (string, []any) { return sqlstore.AgentUpdatesSQL(sqlstore.Postgres, v, 50) },
			"policy": func() (string, []any) {
				return sqlstore.PolicyRowsSQL(sqlstore.Postgres, v, []string{"t_z-1", "t_z-2"})
			},
		}
		before := map[string]float64{}
		for name, q := range queries {
			before[name] = m.rowsRead(q())
		}
		for _, n := range []int{500, 5000} {
			m.private(n, false)
			// Compare settled tables. A vacuum between the two posts per note
			// changes how many pages the threads occupy. ANALYZE alone leaves
			// the cost of an index-only scan dependent on that timing.
			m.exec("VACUUM (ANALYZE) threads")
			for name, q := range queries {
				got := m.rowsRead(q())
				t.Logf("%-11s %5d private: %.0f rows read, %.0f with none", name, n, got, before[name])
				// Small tables it reads whole, whatever it looks for: that is why
				// only the large number counts.
				if n == 5000 && got > before[name]+50 {
					t.Errorf("%s with %d private notes reads %.0f rows, %.0f with none", name, n, got, before[name])
				}
			}
		}
	}
}
