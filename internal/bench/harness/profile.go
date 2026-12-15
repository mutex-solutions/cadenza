package harness

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"

	"github.com/mutex-solutions/cadenza/internal/bench/result"
)

// profile measures what one call of an action costs the server alone: SQL
// statements, bytes and objects allocated, CPU time. Calls go straight to the
// handler, one at a time with nothing else running, so the numbers are the
// server's own (no client, no network).
func profile(ctx context.Context, env *Env, w *World, a Action, n int) (*result.Cost, error) {
	if a.Call == nil || (a.Rotates && !w.addrs.available(ctx)) {
		return nil, nil // timed across clients, or its setup needs several loopback addresses
	}
	n = a.samples(n*8) / 8 // slow actions are profiled less
	if a.Setup != nil {
		if err := a.Setup(ctx, w, n+1); err != nil {
			return nil, err
		}
	}
	if err := serveDirect(ctx, env.Handler, a.Call(w, 0)); err != nil {
		return nil, fmt.Errorf("%s: %w", a.Name, err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	q0, cpu0 := env.Counter.Statements(), processCPU()
	for i := 1; i <= n; i++ {
		if err := serveDirect(ctx, env.Handler, a.Call(w, i)); err != nil {
			return nil, fmt.Errorf("%s: %w", a.Name, err)
		}
	}
	cpu := processCPU() - cpu0
	q := env.Counter.Statements() - q0
	runtime.ReadMemStats(&after)
	f := float64(n)
	return &result.Cost{
		Queries:    float64(q) / f,
		AllocBytes: float64(after.TotalAlloc-before.TotalAlloc) / f,
		Allocs:     float64(after.Mallocs-before.Mallocs) / f,
		CPUMicros:  float64(cpu.Microseconds()) / f,
	}, nil
}

// serveDirect hands call to the handler without a network round trip.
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
	return nil
}
