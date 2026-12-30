package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

const keysOrigin = "https://cadenza.example.com"

// keysSpy records what a server does about keys, in order.
type keysSpy struct {
	did       []string
	reconcile error
	purging   chan struct{}
}

func (s *keysSpy) parts() keyParts {
	return keyParts{
		calls: httpapi.KeyCalls{
			Guard: func(_ *http.Request, e spec.Endpoint) (*accessdomain.Principal, error) {
				s.did = append(s.did, "guard "+e.Name)
				return nil, nil
			},
			Handle: func(_ http.ResponseWriter, _ *http.Request, e spec.Endpoint, _ *accessdomain.Principal) error {
				s.did = append(s.did, "handle "+e.Name)
				return kernel.Forbidden("reached")
			},
		},
		jobs: keyJobs{
			Reconcile: func(_ context.Context, on bool) error {
				s.did = append(s.did, map[bool]string{true: "reconcile on", false: "reconcile off"}[on])
				return s.reconcile
			},
			Loops: []func(context.Context){func(ctx context.Context) {
				close(s.purging)
				<-ctx.Done()
			}},
		},
	}
}

// keysServer is a server with these settings whose key parts are the spy's.
func keysServer(t *testing.T, settings map[string]string, spy *keysSpy) *Server {
	t.Helper()
	dir := t.TempDir()
	set := map[string]string{"CADENZA_DATA_DIR": dir, "CADENZA_DISCOVERY": "off", "CADENZA_PUBLIC_URL": keysOrigin, "CADENZA_UPDATE_CHECK": "off"}
	maps.Copy(set, settings)
	cfg, err := LoadConfig(env(set))
	if err != nil {
		t.Fatal(err)
	}
	migrated.File(t, filepath.Join(dir, "cadenza.db"))
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(io.Discard, nil)), func(o *options) { parts := spy.parts(); o.keys = &parts })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// answered is an answer without the id each request gets.
type answered struct {
	code   int
	header http.Header
	body   spec.Error
}

func askServer(t *testing.T, h http.Handler, method, path string) answered {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, keysOrigin+path, strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(w, r)
	out := answered{code: w.Code, header: w.Header()}
	if err := json.Unmarshal(w.Body.Bytes(), &out.body); err != nil {
		t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
	}
	out.body.Error.RequestID = ""
	out.header.Del(spec.HeaderRequestID)
	return out
}

func (a answered) same(b answered) bool {
	x, _ := json.Marshal([]any{a.code, a.header, a.body})
	y, _ := json.Marshal([]any{b.code, b.header, b.body})
	return string(x) == string(y)
}

func serverFeatures(t *testing.T, s *Server) []string {
	t.Helper()
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", keysOrigin+"/api/v1/version", nil))
	var v spec.Version
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("version: %v: %s", err, w.Body)
	}
	return v.Features
}

func keyCallPath(e spec.Endpoint) string {
	return strings.NewReplacer("{machine}", "m_abcdefghijklmnopqrstuvwx45", "{id}", "kr_abcdefghijklmnopqrstuvwxyz").Replace(e.Path)
}

// While the switch is off, or the address isn't HTTPS, every call about keys
// is an unknown path like any other, and the feature is not named. The same
// server with the switch on reaches the calls.
func TestAgentKeysOffLeaveNoTrace(t *testing.T) {
	onSpy := &keysSpy{}
	on := keysServer(t, map[string]string{agentKeysVar: "on"}, onSpy)
	for name, settings := range map[string]map[string]string{
		"unset":           {},
		"blank":           {agentKeysVar: "  "},
		"off":             {agentKeysVar: "off"},
		"on without TLS":  {agentKeysVar: "on", "CADENZA_PUBLIC_URL": "http://cadenza.example.com"},
		"on under a path": {agentKeysVar: "on", "CADENZA_PUBLIC_URL": keysOrigin + "/cadenza"},
	} {
		t.Run(name, func(t *testing.T) {
			spy := &keysSpy{}
			s := keysServer(t, settings, spy)
			for _, e := range spec.KeyEndpoints {
				path := keyCallPath(e)
				got := askServer(t, s.Handler(), e.Method, path)
				// A path nobody ever used, answered by the same server.
				other := strings.Replace(path, "/api/v1/key-", "/api/v1/nothing-", 1)
				want := askServer(t, s.Handler(), e.Method, other)
				want.body.Error.Message = strings.Replace(want.body.Error.Message, other, path, 1)
				if got.code != http.StatusNotFound || !got.same(want) {
					t.Errorf("%s %s: %+v, want the answer of any unknown path: %+v", e.Method, path, got, want)
				}
			}
			if got := serverFeatures(t, s); !slices.Equal(got, spec.ServerFeatures()) {
				t.Errorf("features %v", got)
			}
			if len(spy.did) != 0 {
				t.Errorf("reached %v", spy.did)
			}
		})
	}
	for _, e := range spec.KeyEndpoints {
		// Nobody is signed in here: that is asked first, but for a helper's calls.
		want, says := http.StatusUnauthorized, "no credentials"
		if e.Auth == spec.AuthKeyHelper {
			want, says = http.StatusForbidden, "reached"
		}
		if got := askServer(t, on.Handler(), e.Method, keyCallPath(e)); got.code != want || got.body.Error.Message != says {
			t.Errorf("on, %s %s: %+v", e.Method, keyCallPath(e), got)
		}
	}
	if !slices.Equal(onSpy.did, []string{"guard key-check", "handle key-check", "guard key-start", "handle key-start", "guard key-report", "handle key-report", "guard key-end", "handle key-end"}) {
		t.Errorf("on reached %v", onSpy.did)
	}
	if got := serverFeatures(t, on); !slices.Equal(got, append(spec.ServerFeatures(), spec.FeatureAgentKeys)) {
		t.Errorf("on, features %v", got)
	}
}

// A helper has no sign-in, so its calls are counted for the address they come
// from: enough for fifty keys in use there, and no more.
func TestAgentKeysHelperCallsAreCounted(t *testing.T) {
	s := keysServer(t, map[string]string{agentKeysVar: "on"}, &keysSpy{})
	for name, limit := range map[string]int{"key-check": 3000, "key-end": 600} {
		e, _ := spec.LookupKey(name)
		for i := range limit + 1 {
			got := askServer(t, s.Handler(), e.Method, keyCallPath(e))
			if refused := got.code == http.StatusTooManyRequests; refused != (i == limit) {
				t.Fatalf("%s, call %d in a minute: %d", name, i+1, got.code)
			}
		}
	}
}

// A mistake in the setting stops the start; it never switches anything on.
func TestAgentKeysSetting(t *testing.T) {
	for set, want := range map[string]bool{"": false, " ": false, "off": false, "OFF": false, "on": true, " ON ": true} {
		c, err := LoadConfig(env(map[string]string{agentKeysVar: set, "CADENZA_PUBLIC_URL": keysOrigin}))
		if err != nil || c.AgentKeys != want {
			t.Errorf("%q: %v %v, want %v", set, c.AgentKeys, err, want)
		}
	}
	for _, set := range []string{"1", "true", "yes", "on on"} {
		if c, err := LoadConfig(env(map[string]string{agentKeysVar: set, "CADENZA_PUBLIC_URL": keysOrigin})); err == nil || c.AgentKeys {
			t.Errorf("%q: %v %v, want an error", set, c.AgentKeys, err)
		}
	}
}

// runUntilServing runs s until it serves, then does what then does and stops it.
func runUntilServing(t *testing.T, s *Server, spy *keysSpy, then func()) error {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	s.serve = func(_ *http.Server, listening func()) error {
		spy.did = append(spy.did, "serve")
		listening()
		then()
		stop()
		// Run stops because of ctx, not because serving failed: an error here
		// would race with it.
		return nil
	}
	return s.Run(ctx)
}

// What was open is settled before the first request, also while the switch is
// off; the purge runs only while it is on.
func TestAgentKeysJobs(t *testing.T) {
	for set, want := range map[string]string{"off": "reconcile off", "on": "reconcile on"} {
		t.Run(set, func(t *testing.T) {
			spy := &keysSpy{purging: make(chan struct{})}
			s := keysServer(t, map[string]string{agentKeysVar: set}, spy)
			if err := runUntilServing(t, s, spy, func() {
				if set == "on" {
					select {
					case <-spy.purging:
					case <-time.After(10 * time.Second): // only a purge that never starts waits this long
					}
				}
			}); err != nil {
				t.Fatal(err)
			}
			// Run waits for its workers, so a purge that started has said so.
			purged := false
			select {
			case <-spy.purging:
				purged = true
			default:
			}
			if purged != (set == "on") {
				t.Errorf("purge ran: %v", purged)
			}
			if !slices.Equal(spy.did, []string{want, "serve"}) {
				t.Errorf("did %v, want %s before serving", spy.did, want)
			}
		})
	}
}

// Requests are purged at the start and every minute, also after a purge that
// failed, and no more once the server stops.
func TestAgentKeysPurgedEveryMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var log bytes.Buffer
		s := &Server{log: slog.New(slog.NewTextHandler(&log, nil))}
		ctx, stop := context.WithCancel(t.Context())
		start, at, done := time.Now(), []time.Duration{}, make(chan struct{})
		go func() {
			defer close(done)
			s.purgeKeys(ctx, func(ctx context.Context, now time.Time) (int, error) {
				at = append(at, now.Sub(start))
				switch len(at) {
				case 1:
					return 0, errors.New("disk full")
				case 3:
					<-ctx.Done()
					return 0, ctx.Err()
				}
				return 4, nil
			})
		}()
		time.Sleep(150 * time.Second)
		stop()
		<-done
		if !slices.Equal(at, []time.Duration{0, time.Minute, 2 * time.Minute}) {
			t.Errorf("purged at %v", at)
		}
		if said := log.String(); strings.Count(said, "\n") != 2 || !strings.Contains(said, "disk full") || !strings.Contains(said, "count=4") {
			t.Errorf("the log says %s, want the failure and what was deleted, and nothing of the stop", said)
		}
	})
}

// A server told to stop while it starts settles what was open and stops
// without an error, as one without requests for keys does.
func TestAgentKeysSettledWhileStopping(t *testing.T) {
	for _, set := range []string{"off", "on"} {
		spy := &keysSpy{purging: make(chan struct{})}
		s := keysServer(t, map[string]string{agentKeysVar: set}, spy)
		s.keys.Reconcile = func(ctx context.Context, _ bool) error {
			if _, ends := ctx.Deadline(); !ends {
				t.Errorf("%s: settling may take for ever", set)
			}
			return ctx.Err()
		}
		s.serve = func(*http.Server, func()) error { return http.ErrServerClosed }
		ctx, stop := context.WithCancel(t.Context())
		stop()
		if err := s.Run(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("%s: %v", set, err)
		}
	}
}

// A server that can't settle what was open doesn't serve.
func TestAgentKeysNotSettledStopsTheStart(t *testing.T) {
	spy := &keysSpy{reconcile: errors.New("disk full")}
	s := keysServer(t, nil, spy)
	if err := runUntilServing(t, s, spy, func() {}); err == nil || slices.Contains(spy.did, "serve") {
		t.Errorf("%v, did %v", err, spy.did)
	}
}

func TestAgentKeysOffSweepDeletesOldHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newServer(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		q := &keydomain.Request{ID: "kr_old", Owner: "o_1", State: keydomain.RequestWaiting}
		if err := s.store.Keys().InTx(ctx, func(r keyuse.Repo) error { return r.AddKeyRequest(ctx, q) }); err != nil {
			t.Fatal(err)
		}
		svc := keyuse.NewService(keyuse.Deps{Store: s.store.Keys()})
		if err := svc.Reconcile(ctx, time.Now().Add(-30*24*time.Hour), false); err != nil {
			t.Fatal(err)
		}
		go s.sweep(ctx)
		synctest.Wait()
		if _, err := s.store.Keys().KeyRequest(ctx, q.Owner, q.ID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if _, err := s.store.Keys().KeyRequest(ctx, q.Owner, q.ID); !kernel.Is(err, kernel.KindNotFound) {
			t.Fatalf("expired history still present: %v", err)
		}
	})
}

func TestAgentKeysOnlyBuildWorkersWhenOn(t *testing.T) {
	s := newServer(t)
	if n := len(s.keys.Loops); n != 0 {
		t.Errorf("built %d key workers while off", n)
	}
	s.cfg.AgentKeys = true
	if n := len(s.newKeyParts().jobs.Loops); n != 2 {
		t.Errorf("built %d key workers while on, want push and purge", n)
	}
}
