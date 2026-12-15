// Package sqlcount wraps a database/sql driver to count statements, time
// them and track open connections. The benchmarks use it for "queries per
// action", the slow-query log and "connections back to baseline"; it works
// the same for SQLite and Postgres because it sits below database/sql.
package sqlcount
