package harness

// A separate open-loop run for MCP: real sessions, held waits and ordinary
// tool traffic, with the server's normal per-account and per-session limits.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const benchMetrics = "local-benchmark-metrics"

// MCPOptions describes a fixed rate or a staircase ending at MaxRate.
type MCPOptions struct {
	Agents, Waiters, Rate, MaxRate int
	Step                           time.Duration
}

type mcpAgent struct {
	cs   *mcp.ClientSession
	post spec.ShowOutput
}

type mcpAuth struct {
	key  string
	base http.RoundTripper
}

func (a mcpAuth) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+a.key)
	return a.base.RoundTrip(r)
}

func (a mcpAgent) call(ctx context.Context, name string, args any) (string, error) {
	r, err := a.cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	if len(r.Content) == 0 {
		return "", fmt.Errorf("%s: empty tool reply", name)
	}
	text, ok := r.Content[0].(*mcp.TextContent)
	if !ok {
		return "", fmt.Errorf("%s: expected text", name)
	}
	if r.IsError {
		return "", fmt.Errorf("%s: %.160s", name, text.Text)
	}
	return text.Text, nil
}

func (a mcpAgent) list(ctx context.Context) error {
	page, err := a.cs.ListTools(ctx, nil)
	if err != nil {
		return err
	}
	if len(page.Tools) != len(mcptools.ToolNames(true)) {
		return fmt.Errorf("unexpected tools/list length: %d", len(page.Tools))
	}
	return nil
}

func connectAgent(ctx context.Context, w *World, i int) (mcpAgent, error) {
	key, err := w.mint(ctx, i%len(w.machines), "codex", fmt.Sprintf("load-%d", i))
	if err != nil {
		return mcpAgent{}, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "codex-mcp-client", Version: "1"}, nil)
	tr := &mcp.StreamableClientTransport{Endpoint: w.c.base + "/api/mcp", DisableStandaloneSSE: true,
		HTTPClient: &http.Client{Transport: mcpAuth{key, w.c.http.Transport}, Timeout: time.Minute}}
	cs, err := client.Connect(ctx, tr, &mcp.ClientSessionOptions{ProtocolVersion: "2025-06-18"})
	if err != nil {
		return mcpAgent{}, err
	}
	a := mcpAgent{cs: cs}
	if err = a.list(ctx); err != nil {
		cs.Close()
		return mcpAgent{}, err
	}
	text, err := a.call(ctx, "post", map[string]any{"new_thread": true, "title": fmt.Sprintf("Plan %d", i), "template": "note",
		"data":      map[string]string{"body": "Try the new layout."},
		"questions": []spec.PostQuestion{{Text: "Keep it?", Choices: []string{"yes", "no"}}}})
	if err == nil {
		err = json.Unmarshal([]byte(text), &a.post)
	}
	if err != nil || len(a.post.QuestionIDs) != 1 || a.post.ThreadID == "" {
		cs.Close()
		if err != nil {
			return mcpAgent{}, err
		}
		return mcpAgent{}, fmt.Errorf("expected a post with one question")
	}
	return a, nil
}

// MCPLoad runs on a fresh, disposable copy of the same library on each engine.
func MCPLoad(ctx context.Context, eng Engine, o Options, m MCPOptions) (int, error) {
	env, err := startServer(ctx, eng, o, true)
	if err != nil {
		return 0, err
	}
	defer env.Close()
	w := &World{c: NewClient(env.URL)}
	defer w.c.CloseIdle()
	for _, machine := range env.Manifest.Machines {
		w.machines = append(w.machines, machine.Key)
	}
	var agents []mcpAgent
	defer func() {
		for _, a := range agents {
			a.cs.Close()
		}
	}()
	for i := range m.Agents + m.Waiters {
		a, err := connectAgent(ctx, w, i)
		if err != nil {
			return 0, fmt.Errorf("agent %d: %w", i, err)
		}
		agents = append(agents, a)
	}
	ctx, stop := context.WithCancelCause(ctx)
	var wg sync.WaitGroup
	defer func() { stop(nil); wg.Wait() }()
	w.c.CloseIdle()
	before := liveBytes()
	for _, a := range agents[m.Agents:] {
		wg.Go(func() { a.hold(ctx, stop) })
	}
	if m.Waiters > 0 {
		if err := w.awaitHolds(ctx, m.Waiters); err != nil {
			return 0, err
		}
		o.logf("%s: %d active, %d waiting, %.1f KiB live per waiter (client + server)", eng.Name, m.Agents, m.Waiters, (liveBytes()-before)/1024/float64(m.Waiters))
	} else {
		o.logf("%s: %d active, no waits", eng.Name, m.Agents)
	}
	return m.steps(ctx, w, agents[:m.Agents], o)
}

func liveBytes() float64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc + m.StackInuse)
}

func (a mcpAgent) hold(ctx context.Context, stop context.CancelCauseFunc) {
	for ctx.Err() == nil {
		text, err := a.call(ctx, "wait", map[string]any{"question_id": a.post.QuestionIDs[0], "seconds": int(mcptools.MaxWait / time.Second)})
		if err != nil {
			stop(err)
			return
		}
		var state spec.WaitOutput
		if json.Unmarshal([]byte(text), &state) != nil || state.Status != spec.QuestionOpen {
			stop(fmt.Errorf("wait did not stay open"))
			return
		}
	}
}

// Check the actual subscriptions, not merely how many goroutines started.
func (w *World) awaitHolds(ctx context.Context, n int) error {
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-deadline.C:
			return fmt.Errorf("did not reach %d simultaneous waits", n)
		case <-tick.C:
			var ready bool
			_, err := w.c.Do(ctx, Call{Method: "GET", Path: "/metrics", Token: benchMetrics, Then: func(b []byte) {
				ready = strings.Contains(string(b), fmt.Sprintf("\ncadenza_bus_subscribers %d\n", n))
			}}, nil)
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			if err != nil || ready {
				return err
			}
		}
	}
}

func (m *MCPOptions) actions(agents []mcpAgent) []Action {
	var actions []Action
	for _, mix := range []struct {
		name   string
		weight float64
	}{{"inbox", 50}, {"open", 25}, {"artifacts", 10}, {"tools/list", 10}, {"post", 5}} {
		tool := mix.name
		actions = append(actions, Action{Name: tool, Rate: mix.weight, Measure: func(ctx context.Context, _ *World, i int) (time.Duration, error) {
			a := agents[i%len(agents)]
			args := map[string]any{}
			switch tool {
			case "tools/list":
				return 0, a.list(ctx)
			case "open":
				args["artifact"] = a.post.ThreadID
			case "post":
				args = map[string]any{"new_thread": true, "title": fmt.Sprintf("Round %d/%d", m.Rate, i), "template": "note", "data": map[string]string{"body": "Ready to review."}}
			}
			_, err := a.call(ctx, tool, args)
			return 0, err
		}})
	}
	return actions
}

// The cumulative wait across pools includes concurrent callers. Compare it
// with process CPU and wall time to distinguish database queues from CPU load.
func (w *World) poolWait(ctx context.Context) (float64, error) {
	var seconds float64
	_, err := w.c.Do(ctx, Call{Method: "GET", Path: "/metrics", Token: benchMetrics, Then: func(raw []byte) {
		for line := range strings.SplitSeq(string(raw), "\n") {
			if strings.HasPrefix(line, "cadenza_db_wait_duration_seconds_total{") {
				_, value, _ := strings.Cut(line, " ")
				n, _ := strconv.ParseFloat(value, 64)
				seconds += n
			}
		}
	}}, nil)
	return seconds, err
}

func (m MCPOptions) steps(ctx context.Context, w *World, agents []mcpAgent, o Options) (int, error) {
	actions := m.actions(agents)
	waited, err := w.poolWait(ctx)
	if err != nil {
		return 0, err
	}
	good := 0
	for {
		l := newOpenLoop(w, actions)
		began, cpu := time.Now(), processCPU()
		sent, _ := l.run(ctx, float64(m.Rate), m.Step)
		cores := (processCPU() - cpu).Seconds() / time.Since(began).Seconds()
		if ctx.Err() != nil {
			return good, context.Cause(ctx)
		}
		now, err := w.poolWait(ctx)
		if err != nil {
			return good, err
		}
		per, all := l.summary()
		_, errs, dropped := l.counts()
		worst := ""
		for name, s := range per {
			if s.P99 > per[worst].P99 {
				worst = name
			}
		}
		o.logf("%d/s: %d scheduled, p50 %.1f p95 %.1f p99 %.1f ms, slowest %s %.1f ms p99, %d errors, %d dropped, %.2f CPUs, %.2fs pool wait",
			m.Rate, sent, all.P50, all.P95, all.P99, worst, per[worst].P99, errs, dropped, cores, now-waited)
		waited = now
		if l.firstErr != nil {
			o.logf("first error: %v", l.firstErr)
		}
		if !passesMCP(sent, m.Rate, m.Step, all.P99, errs, dropped) {
			break
		}
		good = m.Rate
		if good >= m.MaxRate {
			break
		}
		m.Rate = min(2*m.Rate, m.MaxRate)
	}
	return good, nil
}

func passesMCP(sent, rate int, step time.Duration, p99 float64, errs, dropped int) bool {
	return sent > 0 && float64(sent) >= minAchieved*float64(rate)*step.Seconds() && p99 <= 500 && errs == 0 && dropped == 0
}
