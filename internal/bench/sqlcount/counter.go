package sqlcount

import (
	"context"
	"database/sql/driver"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/sqlwatch"
)

// maxSQL is how much of a statement the slow-query log keeps.
const maxSQL = 160

// Counter collects what the wrapped driver sees. It is safe for concurrent use.
type Counter struct {
	slowOver time.Duration

	statements atomic.Int64
	watch      sqlwatch.Watch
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
	c := &Counter{slowOver: slowOver, slow: map[string]*SlowQuery{}}
	c.watch.Record = func(ctx context.Context, query string, args []driver.NamedValue, result driver.Result) {
		callOf(ctx).record(query, args, result)
	}
	c.watch.Observe = func(ctx context.Context, query string, start time.Time) {
		c.observe(callOf(ctx), query, time.Since(start))
	}
	return c
}

// Call counts the statements of one call: those run with its context, and not
// what the server does on its own meanwhile.
type Call struct {
	statements atomic.Int64
	trace      callTrace
	// Trace opts in to argument comparison outside timed benchmarks. Set
	// it before WithCall. It includes last-use writes omitted by Statements.
	Trace func(Execution)
}

type callKey struct{}

// WithCall returns a context whose statements call counts.
func WithCall(ctx context.Context, call *Call) context.Context {
	return context.WithValue(ctx, callKey{}, call)
}

func callOf(ctx context.Context) *Call {
	call, _ := ctx.Value(callKey{}).(*Call)
	return call
}

// Statements is how many the call has run.
func (c *Call) Statements() int64 { return c.statements.Load() }

// lastUse are the statements that write when a sign-in, a machine or an agent
// session was last used. The server runs one at most once a minute, so whether
// a call has it depends on the clock, and no Call counts it.
var lastUse = map[string]bool{"SigninTouchDevice": true, "TouchMachine": true, "TouchAgentSession": true}

// count counts a statement of the call, which may be nil.
func (c *Call) count(query string) {
	if c == nil {
		return
	}
	// sqlc begins each statement with "-- name: Name :kind".
	var words [3]string
	n := 0
	for word := range strings.FieldsSeq(query) {
		words[n] = word
		n++
		if n == len(words) {
			break
		}
	}
	if words[1] == "name:" && lastUse[words[2]] {
		return
	}
	c.statements.Add(1)
}

// Statements is the number of statements executed so far (Exec and Query,
// prepared or not).
func (c *Counter) Statements() int64 { return c.statements.Load() }

// OpenConns is the number of driver connections open now.
func (c *Counter) OpenConns() int64 { return c.watch.Open.Load() }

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

func (c *Counter) observe(call *Call, query string, took time.Duration) {
	c.statements.Add(1)
	call.count(query)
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

// Wrap times the statements of every connection.
func (c *Counter) Wrap(d driver.Driver) driver.Driver { return c.watch.Wrap(d) }
