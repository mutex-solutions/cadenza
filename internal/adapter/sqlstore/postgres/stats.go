package postgres

import "database/sql"

// PoolStats are the connection pools' counters, by pool name, for the
// server's metrics.
func (s *Store) PoolStats() map[string]sql.DBStats {
	return map[string]sql.DBStats{"main": s.db.Stats()}
}
