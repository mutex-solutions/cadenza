package connlimit

import (
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
)

const (
	// maxArriving is how many slow uploads of one address may arrive at once.
	// Behind a proxy all of them have its address.
	maxArriving = 1000
	// slowAfter is when an upload counts as slow: until then it takes no place.
	slowAfter = time.Minute
)

// ErrSlow ends an upload whose client sent nothing for too long, or too little.
var ErrSlow = errors.New("the connection was too slow or was lost")

// longAgo is a deadline that ends a read that is waiting.
var longAgo = time.Unix(1, 0)

// arriving knows the slow uploads by address. When an address has too many,
// the slowest is ended: who sends as little as is allowed never takes the
// place of somebody whose connection is only slow.
type arriving struct {
	most int
	mu   sync.Mutex
	by   map[string]map[*body]bool
}

func (a *arriving) handler(next http.Handler) http.Handler {
	if next == nil {
		next = http.DefaultServeMux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body == nil || r.Body == http.NoBody {
			next.ServeHTTP(w, r)
			return
		}
		b := &body{ReadCloser: r.Body, rc: http.NewResponseController(w), all: a, key: r.RemoteAddr, began: time.Now()}
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			b.key = ipkey.Key(host)
		}
		defer b.done()
		r.Body = b
		next.ServeHTTP(w, r)
	})
}

// slow gives b a place, and ends the slowest upload of its address when there
// are too many. An upload that has its place keeps it.
func (a *arriving) slow(b *body) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.by == nil {
		a.by = map[string]map[*body]bool{}
	}
	of := a.by[b.key]
	if of == nil {
		of = map[*body]bool{}
		a.by[b.key] = of
	}
	of[b] = true
	if len(of) <= a.most {
		return
	}
	var slowest *body
	var least float64
	now := time.Now()
	for u := range of {
		if rate := u.rate(now); slowest == nil || rate < least {
			slowest, least = u, rate
		}
	}
	delete(of, slowest)
	slowest.end()
}

func (a *arriving) remove(b *body) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.by[b.key], b)
	if len(a.by[b.key]) == 0 {
		delete(a.by, b.key)
	}
}

// body is a request's body that may take as long as its bytes keep coming.
type body struct {
	io.ReadCloser
	rc    *http.ResponseController
	all   *arriving
	key   string
	began time.Time
	// Only Read uses these: whether it has counted as slow, and how it ended.
	placed bool
	over   error

	mu    sync.Mutex
	pace  pace
	ended bool
}

func (b *body) Read(p []byte) (int, error) {
	if b.over != nil {
		// net/http watches the connection by now: a new deadline would end the request.
		return 0, b.over
	}
	start := time.Now()
	if err := b.allow(start); err != nil {
		return 0, err
	}
	n, err := b.ReadCloser.Read(p)
	b.mu.Lock()
	b.pace.add(n, start)
	b.mu.Unlock()
	if err != nil {
		b.all.remove(b)
		if ne, ok := errors.AsType[net.Error](err); ok && ne.Timeout() {
			err = ErrSlow
		}
		b.over = err
		return n, err
	}
	if !b.placed && time.Since(b.began) > slowAfter {
		b.placed = true
		b.all.slow(b)
	}
	return n, nil
}

// allow sets the deadline for the next bytes. net/http takes it back once the
// whole body is here.
func (b *body) allow(start time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	left, err := b.pace.left()
	if err != nil || b.ended {
		return ErrSlow
	}
	if err := b.rc.SetReadDeadline(start.Add(left)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}

// end stops the upload, also while it waits for bytes.
func (b *body) end() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.ended {
		b.ended = true
		_ = b.rc.SetReadDeadline(longAgo)
	}
}

// done is after the handler: the connection may serve another request.
func (b *body) done() {
	b.all.remove(b)
	b.mu.Lock()
	b.ended = true
	b.mu.Unlock()
}

func (b *body) rate(now time.Time) float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return float64(b.pace.moved) / max(now.Sub(b.began).Seconds(), 1)
}
