package observe

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// durationBuckets are the histogram's upper bounds in seconds: fine below
// the 25 ms budgets of the busiest reads, coarse above.
var durationBuckets = [...]float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30}

// Requests counts requests and their durations per route pattern and
// status. Recording takes a read lock and a few atomic adds, so it costs
// next to nothing on the hot path; a new route or status takes the write
// lock once.
type Requests struct {
	Work   *tracework.Monitor
	mu     sync.RWMutex
	counts map[routeStatus]*atomic.Uint64
	times  map[string]*histogram
	panics atomic.Uint64
}

type routeStatus struct {
	route  string
	status int
}

type histogram struct {
	statements, queued atomic.Uint64
	buckets            [len(durationBuckets)]atomic.Uint64 // per bucket; summed into cumulative counts when written
	count              atomic.Uint64
	nanos              atomic.Uint64
}

// NewRequests returns empty request metrics.
func NewRequests() *Requests {
	return &Requests{counts: map[routeStatus]*atomic.Uint64{}, times: map[string]*histogram{}}
}

// observe records one finished request and returns its route counters.
func (m *Requests) observe(route string, status int, d time.Duration) *histogram {
	c, h := m.series(route, status)
	c.Add(1)
	h.count.Add(1)
	h.nanos.Add(uint64(max(d, 0)))
	secs := d.Seconds()
	for i, le := range durationBuckets {
		if secs <= le {
			h.buckets[i].Add(1)
			break
		}
	}
	return h
}

func (m *Requests) series(route string, status int) (*atomic.Uint64, *histogram) {
	key := routeStatus{route, status}
	m.mu.RLock()
	c, h := m.counts[key], m.times[route]
	m.mu.RUnlock()
	if c != nil && h != nil {
		return c, h
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.counts[key] == nil {
		m.counts[key] = new(atomic.Uint64)
	}
	if m.times[route] == nil {
		m.times[route] = new(histogram)
	}
	return m.counts[key], m.times[route]
}

// WriteTo writes the request metrics in the Prometheus text format, sorted
// so the output is stable.
func (m *Requests) WriteTo(w io.Writer) (int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cw := &countingWriter{w: w}
	keys := make([]routeStatus, 0, len(m.counts))
	for k := range m.counts {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b routeStatus) int {
		return strings.Compare(a.route+"\x00"+strconv.Itoa(a.status), b.route+"\x00"+strconv.Itoa(b.status))
	})
	header(cw, "cadenza_http_requests_total", "counter", "HTTP requests by route pattern and status.")
	for _, k := range keys {
		fmt.Fprintf(cw, "cadenza_http_requests_total{route=%s,status=\"%d\"} %d\n", quote(k.route), k.status, m.counts[k].Load())
	}
	routes := make([]string, 0, len(m.times))
	for r := range m.times {
		routes = append(routes, r)
	}
	slices.Sort(routes)
	header(cw, "cadenza_http_request_duration_seconds", "histogram", "Time to answer HTTP requests, by route pattern.")
	for _, r := range routes {
		m.times[r].write(cw, quote(r))
	}
	m.writeWork(cw, routes)
	header(cw, "cadenza_http_panics_total", "counter", "Requests whose handler panicked (each is in the log with its request id).")
	fmt.Fprintf(cw, "cadenza_http_panics_total %d\n", m.panics.Load())
	return cw.n, cw.err
}

func (h *histogram) write(w io.Writer, route string) {
	var cum uint64
	for i, le := range durationBuckets {
		cum += h.buckets[i].Load()
		fmt.Fprintf(w, "cadenza_http_request_duration_seconds_bucket{route=%s,le=\"%s\"} %d\n", route, formatFloat(le), cum)
	}
	n := h.count.Load()
	fmt.Fprintf(w, "cadenza_http_request_duration_seconds_bucket{route=%s,le=\"+Inf\"} %d\n", route, n)
	fmt.Fprintf(w, "cadenza_http_request_duration_seconds_sum{route=%s} %s\n", route, formatFloat(float64(h.nanos.Load())/1e9))
	fmt.Fprintf(w, "cadenza_http_request_duration_seconds_count{route=%s} %d\n", route, n)
}

// Family is one metric with its samples, for values read when /metrics is
// scraped (pool sizes, subscribers, goroutines).
type Family struct {
	Name    string
	Type    string // "gauge" or "counter"
	Help    string
	Samples []Sample
}

// Sample is one value of a family, with its labels as name, value pairs.
type Sample struct {
	Labels []string
	Value  float64
}

// WriteFamilies writes families in the Prometheus text format.
func WriteFamilies(w io.Writer, fams []Family) error {
	cw := &countingWriter{w: w}
	for _, f := range fams {
		header(cw, f.Name, f.Type, f.Help)
		for _, s := range f.Samples {
			fmt.Fprintf(cw, "%s%s %s\n", f.Name, labels(s.Labels), formatFloat(s.Value))
		}
	}
	return cw.err
}

func header(w io.Writer, name, typ, help string) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, typ)
}

func labels(pairs []string) string {
	if len(pairs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, pairs[i]+"="+quote(pairs[i+1]))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func quote(v string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(v) + `"`
}

func formatFloat(f float64) string {
	if math.IsInf(f, 1) {
		return "+Inf"
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// countingWriter keeps the first write error, so a long series of Fprintf
// calls is checked once.
type countingWriter struct {
	w   io.Writer
	n   int64
	err error
}

func (c *countingWriter) Write(p []byte) (int, error) {
	if c.err != nil {
		return 0, c.err
	}
	n, err := c.w.Write(p)
	c.n += int64(n)
	c.err = err
	return n, err
}
