package sqlcount

import (
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// maxSQL is how much of a statement the slow-query log keeps.
const maxSQL = 160

// Counter collects what the wrapped driver sees. It is safe for concurrent use.
type Counter struct {
	slowOver time.Duration

	statements atomic.Int64
	open       atomic.Int64
	tracing    atomic.Bool

	mu    sync.Mutex
	slow  map[string]*SlowQuery
	trace map[string]*Traced // nil unless a trace is on
}

// Traced is one statement seen while a trace was on.
type Traced struct {
	SQL   string
	Count int
	Took  time.Duration
}

// StartTrace begins recording every statement; EndTrace returns them, most
// time first. For finding what an action's queries are, not for timed runs.
func (c *Counter) StartTrace() {
	c.mu.Lock()
	c.trace = map[string]*Traced{}
	c.mu.Unlock()
	c.tracing.Store(true)
}

// EndTrace stops the trace and returns what it saw.
func (c *Counter) EndTrace() []Traced {
	c.mu.Lock()
	out := make([]Traced, 0, len(c.trace))
	for _, t := range c.trace {
		out = append(out, *t)
	}
	c.trace = nil
	c.mu.Unlock()
	c.tracing.Store(false)
	sort.Slice(out, func(i, j int) bool { return out[i].Took > out[j].Took })
	return out
}

func (c *Counter) traced(query string, took time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.trace == nil {
		return
	}
	key := strings.Join(strings.Fields(query), " ")
	t, ok := c.trace[key]
	if !ok {
		t = &Traced{SQL: key}
		c.trace[key] = t
	}
	t.Count++
	t.Took += took
}

// SlowQuery is one statement that took longer than the threshold at least once.
type SlowQuery struct {
	SQL   string  `json:"sql"`
	Count int     `json:"count"`
	MaxMs float64 `json:"max_ms"`
}

// New returns a Counter that logs statements slower than slowOver.
func New(slowOver time.Duration) *Counter {
	return &Counter{slowOver: slowOver, slow: map[string]*SlowQuery{}}
}

// Statements is the number of statements executed so far (Exec and Query,
// prepared or not).
func (c *Counter) Statements() int64 { return c.statements.Load() }

// OpenConns is the number of driver connections open now.
func (c *Counter) OpenConns() int64 { return c.open.Load() }

// Slow returns up to n slow statements, slowest first.
func (c *Counter) Slow(n int) []SlowQuery {
	c.mu.Lock()
	out := make([]SlowQuery, 0, len(c.slow))
	for _, q := range c.slow {
		out = append(out, *q)
	}
	c.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].MaxMs != out[j].MaxMs {
			return out[i].MaxMs > out[j].MaxMs
		}
		return out[i].SQL < out[j].SQL
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// ResetSlow forgets the slow statements seen so far (for example after
// building fixtures, which are not part of what is measured).
func (c *Counter) ResetSlow() {
	c.mu.Lock()
	c.slow = map[string]*SlowQuery{}
	c.mu.Unlock()
}

func (c *Counter) observe(query string, took time.Duration) {
	c.statements.Add(1)
	if c.tracing.Load() {
		c.traced(query, took)
	}
	if took < c.slowOver {
		return
	}
	key := normalize(query)
	ms := float64(took) / float64(time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	q, ok := c.slow[key]
	if !ok {
		q = &SlowQuery{SQL: key}
		c.slow[key] = q
	}
	q.Count++
	q.MaxMs = max(q.MaxMs, ms)
}

// normalize collapses whitespace and shortens a statement for the log.
func normalize(query string) string {
	s := strings.Join(strings.Fields(query), " ")
	if len(s) > maxSQL {
		s = s[:maxSQL] + "…"
	}
	return s
}
