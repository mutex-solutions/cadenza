// Package dataset builds a realistic Cadenza library for the benchmarks:
// thousands of artifacts across many machines and agent sessions, with
// versions, files, questions, answers, owner notes, agent replies and the
// events all of these make. It goes through the real services (never raw
// SQL), so it stays valid as the schema changes, and it is deterministic for
// a seed: the same shape gives the same library apart from random ids.
//
// Built SQLite databases are cached per schema digest and generator version,
// so a benchmark run normally starts from a copy instead of rebuilding.
package dataset
