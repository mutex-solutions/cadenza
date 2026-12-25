package result

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/bench/stats"
)

// Schema is the version of this format; readers reject other versions.
const Schema = 1

// Run is one run of the suite, on one or more engines.
type Run struct {
	Schema  int      `json:"schema"`
	Tier    string   `json:"tier"`
	Commit  string   `json:"commit,omitempty"`
	Started string   `json:"started"`
	Machine Machine  `json:"machine"`
	Engines []Engine `json:"engines"`
	// BinaryBytes and ImageBytes are the server binary and container image
	// sizes, when the caller measured them.
	BinaryBytes int64 `json:"binary_bytes,omitempty"`
	ImageBytes  int64 `json:"image_bytes,omitempty"`
}

// Machine is where the run happened.
type Machine struct {
	GoVersion string `json:"go"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	CPUs      int    `json:"cpus"`
}

// Engine is everything measured on one database engine.
type Engine struct {
	Name    string   `json:"name"`
	Dataset Dataset  `json:"dataset"`
	Actions []Action `json:"actions"`
	// Stalls is what stopped while the actions were measured.
	Stalls Stalls   `json:"stalls"`
	Health Health   `json:"health"`
	Growth []Growth `json:"query_growth,omitempty"`
	Load   *Load    `json:"load,omitempty"`
	Soak   *Soak    `json:"soak,omitempty"`
}

// Dataset is the library the run measured on.
type Dataset struct {
	Artifacts int `json:"artifacts"`
	Posts     int `json:"posts"`
	Questions int `json:"questions"`
	Replies   int `json:"replies"`
	Files     int `json:"files"`
	Machines  int `json:"machines"`
	Sessions  int `json:"sessions"`
	// Copies is how many copies the owner received from other people.
	Copies       int     `json:"copies"`
	Cached       bool    `json:"cached"`
	BuildSeconds float64 `json:"build_seconds"`
}

// Action is one action's latency under the expected background load, and
// its cost measured alone.
type Action struct {
	Name       string        `json:"name"`
	Endpoint   string        `json:"endpoint"`
	Latency    stats.Summary `json:"latency"`
	Errors     int           `json:"errors,omitempty"`
	FirstError string        `json:"first_error,omitempty"`
	Skipped    string        `json:"skipped,omitempty"`
	KnownIssue string        `json:"known_issue,omitempty"`
	// SetupError is set when preparing the action's calls failed: the
	// action was not measured, or only in part, and the run fails.
	SetupError string `json:"setup_error,omitempty"`
	Cost       *Cost  `json:"cost,omitempty"`
}

// Cost is what one call of an action costs the server, on average.
type Cost struct {
	Queries    float64 `json:"queries"`
	AllocBytes float64 `json:"alloc_bytes"`
	Allocs     float64 `json:"allocs"`
	CPUMicros  float64 `json:"cpu_us"`
}

// Health is the server's state around the run.
type Health struct {
	StartupMs          float64              `json:"startup_ms"`
	GoroutinesBaseline int                  `json:"goroutines_baseline"`
	GoroutinesAfter    int                  `json:"goroutines_after"`
	ConnsBaseline      int64                `json:"db_conns_baseline"`
	ConnsAfter         int64                `json:"db_conns_after"`
	Settled            bool                 `json:"settled"`
	HeapAfterMB        float64              `json:"heap_after_mb"`
	SlowQueries        []sqlcount.SlowQuery `json:"slow_queries,omitempty"`
}

// Growth compares an action's queries per call on a small and a large library.
type Growth struct {
	Action       string  `json:"action"`
	SmallLibrary int     `json:"small_artifacts"`
	Small        float64 `json:"small_queries"`
	Large        float64 `json:"large_queries"`
}

// Grew reports whether the action makes more queries on the larger library.
func (g Growth) Grew() bool { return g.Large > g.Small+0.01 }

// Find returns the named action.
func (e Engine) Find(name string) (Action, bool) {
	for _, a := range e.Actions {
		if a.Name == name {
			return a, true
		}
	}
	return Action{}, false
}

// Write saves r as indented JSON.
func Write(path string, r Run) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

// Read loads a run and checks its format version.
func Read(path string) (Run, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Run{}, err
	}
	var r Run
	if err := json.Unmarshal(b, &r); err != nil {
		return Run{}, fmt.Errorf("%s: %w", path, err)
	}
	if r.Schema != Schema {
		return Run{}, fmt.Errorf("%s: result format %d, this tool reads %d", path, r.Schema, Schema)
	}
	return r, nil
}
