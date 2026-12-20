// Package dataset builds a realistic Cadenza library for the benchmarks:
// thousands of artifacts across many machines and agent sessions. It goes
// through the real services (never raw SQL), so it stays valid as the schema
// changes, and it is deterministic for a seed apart from random ids.
//
// Built SQLite databases are cached per schema digest and generator version,
// so a benchmark run normally starts from a copy instead of rebuilding.
package dataset
