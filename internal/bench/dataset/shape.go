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

import "github.com/mutex-solutions/cadenza/internal/media"

// GeneratorVersion changes whenever the generator makes a different library,
// which invalidates the cache.
const GeneratorVersion = 2 // 2: posts and replies record their files (artifact_files)

// Password is the owner password of every generated library. Benchmark data
// only; it never protects anything real.
const Password = "bench horse battery staple"

// Shape is what to build.
type Shape struct {
	Artifacts          int    `json:"artifacts"`
	Machines           int    `json:"machines"`
	SessionsPerMachine int    `json:"sessions_per_machine"`
	Seed               uint64 `json:"seed"`
}

// Standard is the library the budgets are measured on (ADR-0018).
func Standard() Shape {
	return Shape{Artifacts: 10000, Machines: 20, SessionsPerMachine: 25, Seed: 1}
}

// Scaled is s with a different number of artifacts, machines and sessions
// kept in proportion (at least two each), used to check that queries per
// action do not grow with library size.
func (s Shape) Scaled(artifacts int) Shape {
	if s.Artifacts == 0 || artifacts == s.Artifacts {
		return s
	}
	out := s
	out.Artifacts = artifacts
	out.Machines = max(2, s.Machines*artifacts/s.Artifacts)
	out.SessionsPerMachine = max(2, s.SessionsPerMachine*artifacts/s.Artifacts)
	return out
}

// Manifest is what the benchmarks need to drive a built library: keys and a
// sample of the ids in it.
type Manifest struct {
	Generator int    `json:"generator"`
	Schema    string `json:"schema"`
	Shape     Shape  `json:"shape"`
	Counts    Counts `json:"counts"`
	// BuildSeconds is how long the build took (not a copy from the cache).
	BuildSeconds float64 `json:"build_seconds"`

	Machines []Machine       `json:"machines"`
	Sessions []Session       `json:"sessions"`
	Threads  []ThreadRef     `json:"threads"`
	Files    []media.FileRef `json:"files"`
	Notes    []NoteRef       `json:"notes"`
}

// Counts is how much the library holds.
type Counts struct {
	Threads   int `json:"threads"`
	Posts     int `json:"posts"`
	Questions int `json:"questions"`
	Answers   int `json:"answers"`
	Replies   int `json:"replies"`
	Files     int `json:"files"`
}

// Machine is a paired machine and its key.
type Machine struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}

// Session is one agent session on a machine. A benchmark mints a fresh key
// for it with the machine key (session keys expire when idle).
type Session struct {
	Machine  int    `json:"machine"`
	Agent    string `json:"agent"`
	External string `json:"external"`
}

// ThreadRef is a sampled thread with the session that started it.
type ThreadRef struct {
	ID      string   `json:"id"`
	Session int      `json:"session"`
	Posts   []string `json:"posts"`
}

// NoteRef is an owner note the session's agent has not replied to yet.
type NoteRef struct {
	ReplyID string `json:"reply"`
	Session int    `json:"session"`
}

// Sample sizes kept in the manifest.
const (
	sampleThreads = 2000
	sampleFiles   = 500
	sampleNotes   = 500
)
