package sqlite

import "database/sql"

// PoolStats are the connection pools' counters, by pool name, for the
// server's metrics: the one writer and the readers (one pool in memory).
func (s *Store) PoolStats() map[string]sql.DBStats {
	if s.p.Read == s.p.Write {
		return map[string]sql.DBStats{"main": s.p.Write.Stats()}
	}
	return map[string]sql.DBStats{"write": s.p.Write.Stats(), "read": s.p.Read.Stats()}
}

// WALStats is what the checkpointer has done, for the server's metrics.
type WALStats struct {
	LogPages    int64  // pages in the write-ahead log at the last checkpoint
	Checkpoints uint64 // checkpoint passes since start
	Restarts    uint64 // times the log was restarted
	Failures    uint64 // passes that failed
	Failing     bool   // the last pass failed (/healthz fails too)
}

// WALStats reports the checkpointer's counters; false for an in-memory
// database, which has none.
func (s *Store) WALStats() (WALStats, bool) {
	c, ok := s.p.Upkeep().(*checkpointer)
	if !ok {
		return WALStats{}, false
	}
	return WALStats{LogPages: c.stats.logPages.Load(), Checkpoints: c.stats.passes.Load(), Restarts: c.stats.restarts.Load(),
		Failures: c.stats.failures.Load(), Failing: c.Err() != nil}, true
}
