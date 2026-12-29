package postgres

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// Idle sessions that wake up at the same moment stay within what a machine may
// have in use.
func TestIdleSessionsWakeUpWithinTheLimit(t *testing.T) {
	s := openEmpty(t)
	storetest.WakeAtOnce(t, s, func(machineID string, n int) {
		used := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
		if _, err := s.p.Write.ExecContext(t.Context(), `INSERT INTO agent_sessions (id, owner_id, machine_id, agent, external_id, cwd, repo, key_hash, created_at, last_used_at)
			SELECT 's_live' || n, owner_id, id, 'claude-code', 'live-' || n, '', '', 'live-' || n, $2::bigint, $2::bigint
			FROM machines, generate_series(1, $3::int) n WHERE id = $1`, machineID, used, n); err != nil {
			t.Fatal(err)
		}
	})
}
