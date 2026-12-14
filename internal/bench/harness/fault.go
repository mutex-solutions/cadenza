package harness

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Fault is a deliberate defect injected in front of the server, to prove the
// suite catches it (the self-test). The zero Fault injects nothing.
type Fault struct {
	// SlowEndpoint is a spec endpoint name (e.g. "thread-view") whose
	// requests are delayed by Delay.
	SlowEndpoint string
	Delay        time.Duration
	// LeakBytes is retained forever on every request: a memory leak.
	LeakBytes int
}

// ParseSlow reads "endpoint=duration", e.g. "thread-view=5ms".
func ParseSlow(s string) (Fault, error) {
	name, dur, ok := strings.Cut(s, "=")
	if !ok {
		return Fault{}, fmt.Errorf("want endpoint=duration, got %q", s)
	}
	if _, found := spec.Lookup(name); !found {
		return Fault{}, fmt.Errorf("no spec endpoint named %q", name)
	}
	d, err := time.ParseDuration(dur)
	if err != nil {
		return Fault{}, err
	}
	return Fault{SlowEndpoint: name, Delay: d}, nil
}

func (f Fault) wrap(next http.Handler) http.Handler {
	if f.SlowEndpoint == "" && f.LeakBytes == 0 {
		return next
	}
	slow := http.NewServeMux()
	if e, ok := spec.Lookup(f.SlowEndpoint); ok {
		slow.Handle(e.Method+" "+e.Path, next)
	}
	held := &leak{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.LeakBytes > 0 {
			held.retain(f.LeakBytes)
		}
		if _, pattern := slow.Handler(r); pattern != "" {
			time.Sleep(f.Delay)
		}
		next.ServeHTTP(w, r)
	})
}

// leak keeps every block it is given, which is the defect.
type leak struct {
	mu     sync.Mutex
	blocks [][]byte
}

func (l *leak) retain(n int) {
	l.mu.Lock()
	l.blocks = append(l.blocks, make([]byte, n))
	l.mu.Unlock()
}
