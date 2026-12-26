package harness

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
)

// profile measures what one call of an action costs the server alone: SQL
// statements, bytes and objects allocated, CPU time. Calls go straight to the
// handler, one at a time with nothing else running, so the numbers are the
// server's own (no client, no network). Statements are those of the calls: an
// open event stream checks its sign-in every few seconds meanwhile.
func profile(ctx context.Context, env *Env, w *World, a Action, n int) (*result.Cost, error) {
	if a.Call == nil || (a.Rotates && !w.addrs.available(ctx)) {
		return nil, nil // timed across clients, or its setup needs several loopback addresses
	}
	n = a.samples(n*8) / 8 // slow actions are profiled less
	if err := w.takeBack(ctx, 0); err != nil {
		return nil, err
	}
	if a.Setup != nil {
		if err := a.Setup(ctx, w, n+1); err != nil {
			return nil, err
		}
	}
	if err := serveDirect(ctx, env.Handler, a.Call(w, 0)); err != nil {
		return nil, fmt.Errorf("%s: %w", a.Name, err)
	}
	defer env.keepSearch(ctx)
	if err := env.restSearch(ctx); err != nil {
		return nil, err
	}
	if dir := os.Getenv(TraceEnv); dir != "" {
		stop, err := trace(env, dir, a.Name, n)
		if err != nil {
			return nil, err
		}
		defer stop()
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	var calls sqlcount.Call
	counted, cpu0 := sqlcount.WithCall(ctx, &calls), processCPU()
	for i := 1; i <= n; i++ {
		if err := serveDirect(counted, env.Handler, a.Call(w, i)); err != nil {
			return nil, fmt.Errorf("%s: %w", a.Name, err)
		}
	}
	cpu := processCPU() - cpu0
	runtime.ReadMemStats(&after)
	f := float64(n)
	return &result.Cost{
		Queries:    float64(calls.Statements()) / f,
		AllocBytes: float64(after.TotalAlloc-before.TotalAlloc) / f,
		Allocs:     float64(after.Mallocs-before.Mallocs) / f,
		CPUMicros:  float64(cpu.Microseconds()) / f,
	}, nil
}

func serveDirect(ctx context.Context, h http.Handler, call Call) error {
	req, err := newRequest(ctx, "", call)
	if err != nil {
		return err
	}
	// Calls come from this computer, as over the network, so a server in
	// Local mode answers them.
	req.RemoteAddr = "127.0.0.1:40000"
	if call.From != "" {
		req.RemoteAddr = call.From + ":40000"
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code >= 300 {
		return fmt.Errorf("%s %s: %d %s", call.Method, call.Path, rec.Code, rec.Body.String())
	}
	if call.Then != nil {
		call.Then(rec.Body.Bytes())
	}
	return nil
}

// TraceEnv names a folder: with it set, profiling an action also writes its
// CPU profile (<action>.pprof) and its SQL statements with calls and time per
// call (<action>.sql) there. For finding causes; the trace costs time itself.
const TraceEnv = "CADENZA_BENCH_TRACE"

// traceHz samples often enough to see where twenty short calls spend their time.
const traceHz = 5000

func trace(env *Env, dir, name string, n int) (func(), error) {
	if err := os.MkdirAll(dir, 0o700); err != nil { //nolint:gosec // the developer's own folder, from TraceEnv
		return nil, err
	}
	f, err := os.Create(filepath.Join(dir, name+".pprof")) //nolint:gosec // the developer's own folder, from TraceEnv
	if err != nil {
		return nil, err
	}
	runtime.SetCPUProfileRate(traceHz) // set before the start, which then keeps it (and says so once on stderr)
	if err := pprof.StartCPUProfile(f); err != nil {
		f.Close()
		return nil, err
	}
	env.Counter.StartTrace()
	return func() {
		pprof.StopCPUProfile()
		f.Close()
		var b []byte
		for _, t := range env.Counter.EndTrace() {
			b = fmt.Appendf(b, "%6.2f x %8.1f us  %s\n", float64(t.Count)/float64(n), float64(t.Took.Microseconds())/float64(n), t.SQL)
		}
		_ = os.WriteFile(filepath.Join(dir, name+".sql"), b, 0o600) //nolint:gosec // the developer's own folder, from TraceEnv
	}, nil
}
