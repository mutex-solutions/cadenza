package sqlite

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// Idle sessions that wake up at the same moment stay within what a machine may
// have in use.
func TestIdleSessionsWakeUpWithinTheLimit(t *testing.T) {
	s := openMemory(t)
	storetest.WakeAtOnce(t, s, func(machineID string, n int) {
		used := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
		if _, err := s.p.Write.ExecContext(t.Context(), `WITH RECURSIVE c(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM c WHERE n < ?3) INSERT INTO agent_sessions (id, owner_id, machine_id, agent, external_id, cwd, repo, key_hash, created_at, last_used_at)
			SELECT 's_live' || n, owner_id, id, 'claude-code', 'live-' || n, '', '', 'live-' || n, ?2, ?2 FROM machines, c WHERE id = ?1`, machineID, used, n); err != nil {
			t.Fatal(err)
		}
	})
}
