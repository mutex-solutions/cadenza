package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// busyStore is a database whose health write goes through write, and whose
// last write of anybody was at wrote.
type busyStore struct {
	infrastructure.Store
	wrote time.Time

	mu    sync.Mutex // a check that was given up may still be at it
	write func(context.Context) error
	tries int
}

func (s *busyStore) becomes(write func(context.Context) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.write = write
}

func (s *busyStore) Ping(context.Context) error  { return nil }
func (s *busyStore) LastWrite() time.Time        { return s.wrote }
func (s *busyStore) Settings() sqlstore.Settings { return busySettings{s: s} }

type busySettings struct {
	sqlstore.Settings
	s *busyStore
}

func (b busySettings) SetSetting(ctx context.Context, _, _ string) error {
	b.s.mu.Lock()
	b.s.tries++
	write := b.s.write
	b.s.mu.Unlock()
	if err := write(ctx); err != nil {
		return kernel.Internal(err, "set setting")
	}
	return nil
}

func answers(context.Context) error { return nil }

// late is a write that doesn't get its turn before its time is up.
func late(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func fails(err error) func(context.Context) error {
	return func(context.Context) error { return err }
}

type healthProbe struct {
	t    *testing.T
	h    *health
	logs *bytes.Buffer
}

func probing(t *testing.T, store *busyStore) healthProbe {
	var logs bytes.Buffer
	s := &Server{store: store, log: slog.New(slog.NewTextHandler(&logs, nil))}
	return healthProbe{t: t, h: &health{s: s, storage: failingCheck{}}, logs: &logs}
}

const (
	bodyOK      = `{"database":"ok","status":"ok","storage":"ok"}`
	bodySlow    = `{"database":"ok","slow":"database","status":"ok","storage":"ok"}`
	bodyFailing = `{"database":"failing","status":"unavailable","storage":"ok"}`
)

// want asks /healthz once and compares its answer.
func (p healthProbe) want(when, body string) {
	p.t.Helper()
	start := time.Now()
	rec := httptest.NewRecorder()
	p.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	status := http.StatusOK
	if body == bodyFailing {
		status = http.StatusServiceUnavailable
	}
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != status || got != body {
		p.t.Fatalf("%s: %d %s, want %d %s", when, rec.Code, got, status, body)
	}
	if took := time.Since(start); took > healthTimeout {
		p.t.Fatalf("%s: answered after %v", when, took)
	}
}

// A server whose own check is late stays healthy for as long as other writes
// get through, and says that it is slow.
func TestHealthOfABusyDatabaseIsSlow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &busyStore{write: late}
		p := probing(t, store)
		for range 30 {
			store.wrote = time.Now()
			p.want("busy", bodySlow)
			time.Sleep(10 * time.Second)
		}
		if !strings.Contains(p.logs.String(), "health check slow") || strings.Contains(p.logs.String(), "health check failed") {
			t.Fatalf("log: %s", p.logs)
		}
		store.becomes(answers)
		p.want("its turn came", bodyOK)
	})
}

// A database that takes nothing any more is failing within about 30 s of
// probing, whichever usual interval the probe has, and healthy with the first
// check or the first write that gets through.
func TestHealthOfADatabaseThatIsGoneFails(t *testing.T) {
	for _, every := range []time.Duration{time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second} {
		t.Run(every.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := &busyStore{write: answers}
				p := probing(t, store)
				p.want("before", bodyOK)
				store.write, store.wrote = late, time.Now()
				gone, misses := time.Now(), 0
				for tick := gone.Add(every); ; tick = tick.Add(every) {
					time.Sleep(time.Until(tick)) // a probe asks at fixed times, however long an answer takes
					rec := httptest.NewRecorder()
					p.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
					if rec.Code == http.StatusServiceUnavailable {
						break
					}
					misses++
				}
				if took := time.Since(gone); took > 35*time.Second || misses == 0 {
					t.Fatalf("failing after %v and %d slow answers", took, misses)
				}
				time.Sleep(every + healthCacheFor)
				p.want("still gone", bodyFailing)
				time.Sleep(healthCacheFor)
				store.wrote = time.Now()
				p.want("somebody's write got through", bodySlow)
				time.Sleep(healthCacheFor)
				store.becomes(answers)
				p.want("back", bodyOK)
			})
		})
	}
}

// One late check says nothing, however long ago the last write was.
func TestHealthNeedsMoreThanOneLateCheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &busyStore{write: answers, wrote: time.Now()}
		p := probing(t, store)
		for range 3 {
			time.Sleep(time.Hour)
			store.becomes(late)
			p.want("late once", bodySlow)
			time.Sleep(time.Minute)
			store.becomes(answers)
			p.want("in time", bodyOK)
		}
	})
}

type sqliteCode int

func (c sqliteCode) Error() string { return "sqlite" }
func (c sqliteCode) Code() int     { return int(c) }

type pgState string

func (s pgState) Error() string    { return "postgres" }
func (s pgState) SQLState() string { return string(s) }

// What the database itself says is broken fails at once, also while other
// writes got through a moment ago, and a late check afterwards doesn't undo it.
func TestHealthOfABrokenDatabaseFailsAtOnce(t *testing.T) {
	for name, err := range map[string]error{
		"sqlite full": sqliteCode(13), "sqlite read-only": sqliteCode(8), "sqlite damaged": sqliteCode(11), "sqlite disk": sqliteCode(4874),
		"postgres full": pgState("53100"), "postgres read-only": pgState("25006"), "postgres stopping": pgState("57P01"),
		"away": errors.New("connection refused"),
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := &busyStore{write: fails(err), wrote: time.Now()}
				p := probing(t, store)
				p.want("broken", bodyFailing)
				time.Sleep(healthCacheFor)
				store.becomes(late)
				p.want("broken, then late", bodyFailing)
				time.Sleep(healthCacheFor)
				store.becomes(answers)
				p.want("repaired", bodyOK)
			})
		})
	}
}

// The databases' own words for "not your turn yet" are a late check too.
func TestHealthOfALockedDatabaseIsSlow(t *testing.T) {
	for name, err := range map[string]error{"sqlite busy": sqliteCode(5), "sqlite interrupted": sqliteCode(9), "postgres canceled": pgState("57014"), "postgres locked": pgState("55P03")} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { probing(t, &busyStore{write: fails(err)}).want("locked", bodySlow) })
		})
	}
}

// A write that hangs and doesn't notice that its time is up doesn't hold the
// answer, and no second one starts beside it.
func TestHealthDoesNotWaitForAWriteThatHangs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hangs := make(chan struct{})
		store := &busyStore{write: func(context.Context) error { <-hangs; return nil }}
		p := probing(t, store)
		p.want("hangs", bodySlow)
		time.Sleep(20 * time.Second)
		p.want("hangs for long", bodyFailing)
		synctest.Wait()
		if store.tries != 1 {
			t.Fatalf("%d writes at once", store.tries)
		}
		close(hangs)
		time.Sleep(healthCacheFor)
		p.want("goes on", bodyOK)
	})
}

// The parts keep their words, and "slow" is there only while something is.
func TestHealthFieldsStay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := probing(t, &busyStore{write: late})
		p.h.mail = func() error { return errors.New("no TLS") }
		rec := httptest.NewRecorder()
		p.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		var got map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusServiceUnavailable || got["mail"] != "failing" || got["status"] != "unavailable" || got["database"] != "ok" || got["slow"] != "database" {
			t.Fatalf("%d %v", rec.Code, got)
		}
	})
}
