package dataset

import "github.com/mutex-solutions/cadenza/internal/media"

// GeneratorVersion changes whenever the generator makes a different library,
// which invalidates the cache.
const GeneratorVersion = 4

// Password is the owner password of every generated library. Benchmark data
// only; it never protects anything real.
const Password = "bench horse battery staple"

// Shape is what to build.
type Shape struct {
	Artifacts          int `json:"artifacts"`
	Machines           int `json:"machines"`
	SessionsPerMachine int `json:"sessions_per_machine"`
	// Received is how many artifacts other people sent the owner, who
	// accepted them: the library shows them as Shared with you.
	Received int    `json:"received"`
	Seed     uint64 `json:"seed"`
}

// Standard is the library the budgets are measured on.
func Standard() Shape {
	return Shape{Artifacts: 10000, Machines: 20, SessionsPerMachine: 25, Received: 600, Seed: 1}
}

// Scaled is s with a different number of artifacts, machines, sessions and
// received artifacts kept in proportion (at least two each), used to check that queries per
// action do not grow with library size.
func (s Shape) Scaled(artifacts int) Shape {
	if s.Artifacts == 0 || artifacts == s.Artifacts {
		return s
	}
	out := s
	out.Artifacts = artifacts
	out.Machines = max(2, s.Machines*artifacts/s.Artifacts)
	out.SessionsPerMachine = max(2, s.SessionsPerMachine*artifacts/s.Artifacts)
	out.Received = s.Received * artifacts / s.Artifacts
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
	// Copies counts the stored copies of what the owner received: more than
	// Shape.Received, as some artifacts arrived twice.
	Copies int `json:"copies"`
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

const (
	sampleThreads = 2000
	sampleFiles   = 500
	sampleNotes   = 500
)
