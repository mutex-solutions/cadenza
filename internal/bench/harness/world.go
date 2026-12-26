package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// fixtureThreads is how many threads the probe agent starts for the
// actions that need threads of a fixed shape (three posts each), so queries
// per action compare across library sizes.
const fixtureThreads = 20

// loadThreads is how many open threads each agent has during the load test
// and the soak. An agent has a few in the library, and opening a thread costs
// more with every version: a long soak on those few would measure threads of
// a thousand versions instead of the server.
const loadThreads = 40

// World is everything the actions need: credentials and ids, made at the
// start of a run and read-only afterwards (except the per-action queues each
// Setup fills before its action runs, and the threads added before the load test).
type World struct {
	c        *Client
	m        dataset.Manifest
	run      string
	owner    string
	machines []string // machine keys, by manifest index
	agents   []agent  // one live session per machine: the background agents
	probe    agent    // the session the measured agent calls use
	example  json.RawMessage
	fixtures []fixture
	latest   int64 // latest event sequence number at setup
	addrs    *addrPool
	seq      atomic.Int64
	asked    asked

	publishers  []dataset.FirstShare
	batches     []spec.ShowOutput
	queue       []string          // filled by an action's Setup, used by its calls
	latestPosts map[string]string // thread id to latest post id, filled by thread-status setup
	file        media.FileRef     // a stored file the owner's uploads use (ownerFile)
	pairs       []spec.PairStartOutput
	watch       *watcher // the owner's live stream, once opened
}

type agent struct {
	key     string
	threads []string
}

type fixture struct {
	id    string
	posts []string
}

// NewWorld logs in, starts agent sessions and builds the fixtures.
func NewWorld(ctx context.Context, c *Client, m dataset.Manifest) (*World, error) {
	w := &World{c: c, m: m, run: fmt.Sprintf("r%d", time.Now().UnixNano()), addrs: newAddrPool(c.base)}
	var login spec.LoginOutput
	if _, err := c.Do(ctx, Call{Method: "POST", Path: "/api/v1/auth/login", Body: spec.LoginInput{Password: dataset.Password}}, &login); err != nil {
		return nil, fmt.Errorf("log in: %w", err)
	}
	w.owner = login.Token
	for _, mm := range m.Machines {
		w.machines = append(w.machines, mm.Key)
	}
	steps := []func(context.Context) error{w.startAgents, w.loadExample, w.buildFixtures, w.findLatestEvent}
	for _, step := range steps {
		if err := step(ctx); err != nil {
			return nil, err
		}
	}
	return w, nil
}

// startAgents mints a key for the first session of every machine, as an
// agent resuming its work would, plus one session for the measured calls.
// Each agent continues the open threads on its machine.
func (w *World) startAgents(ctx context.Context) error {
	seen := map[int]bool{}
	for _, s := range w.m.Sessions {
		if seen[s.Machine] {
			continue
		}
		seen[s.Machine] = true
		key, err := w.mint(ctx, s.Machine, s.Agent, s.External)
		if err != nil {
			return err
		}
		var open spec.ThreadList
		if _, err := w.c.Do(ctx, Call{Method: "GET", Path: "/api/v1/threads", Token: key}, &open); err != nil {
			return err
		}
		a := agent{key: key}
		for _, t := range open.Threads {
			a.threads = append(a.threads, t.ID)
		}
		w.agents = append(w.agents, a)
	}
	key, err := w.mint(ctx, 0, "claude-code", "bench-probe-"+w.run)
	w.probe = agent{key: key}
	return err
}

func (w *World) mint(ctx context.Context, machine int, agentName, external string) (string, error) {
	var out spec.SessionKeyOutput
	_, err := w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/sessions", Token: w.machines[machine],
		Body: spec.SessionKeyInput{Agent: agentName, AgentSessionID: external}}, &out)
	if err != nil {
		return "", fmt.Errorf("session key: %w", err)
	}
	return out.SessionKey, nil
}

// loadExample fetches the progress template's example, the body of every
// measured post.
func (w *World) loadExample(ctx context.Context) error {
	var info spec.TemplateInfo
	if _, err := w.c.Do(ctx, Call{Method: "GET", Path: "/api/v1/templates/progress", Token: w.owner}, &info); err != nil {
		return err
	}
	w.example = info.Example
	return nil
}

func (w *World) buildFixtures(ctx context.Context) error {
	for i := range fixtureThreads {
		var f fixture
		for j := range 3 {
			in := w.postInput(fmt.Sprintf("Fixture %d", i), f.id)
			in.NewThread = f.id == ""
			var out spec.ShowOutput
			if _, err := w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/posts", Token: w.probe.key, Body: in}, &out); err != nil {
				return fmt.Errorf("fixture %d.%d: %w", i, j, err)
			}
			f.id = out.ThreadID
			f.posts = append(f.posts, out.PostID)
		}
		w.fixtures = append(w.fixtures, f)
	}
	return w.giveEveryAgentThreads(ctx, 1)
}

// giveEveryAgentThreads starts threads for the agents that have fewer than
// atLeast open ones.
func (w *World) giveEveryAgentThreads(ctx context.Context, atLeast int) error {
	for i := range w.agents {
		a := &w.agents[i]
		for len(a.threads) < atLeast {
			in := w.postInput("Fresh start", "")
			in.NewThread = true
			var out spec.ShowOutput
			if _, err := w.c.Do(ctx, Call{Method: "POST", Path: "/api/v1/posts", Token: a.key, Body: in}, &out); err != nil {
				return err
			}
			a.threads = append(a.threads, out.ThreadID)
		}
	}
	return nil
}

// postInput is a measured post: the progress template, a unique retry id.
func (w *World) postInput(title, threadID string) spec.ShowInput {
	return spec.ShowInput{ThreadID: threadID, Title: title, Summary: "Benchmark round with **markdown**.",
		RetryID: fmt.Sprintf("%s-%d", w.run, w.seq.Add(1)), Attachments: []spec.Attachment{{Template: "progress", Data: w.example}}}
}

// findLatestEvent pages through the event log once to learn its end.
func (w *World) findLatestEvent(ctx context.Context) error {
	for {
		var out spec.EventList
		if _, err := w.c.Do(ctx, Call{Method: "GET", Path: fmt.Sprintf("/api/v1/events?after=%d", w.latest), Token: w.owner}, &out); err != nil {
			return err
		}
		if out.Reset || len(out.Events) == 0 {
			return nil
		}
		w.latest = out.Last
	}
}

// thread returns a sampled library thread for call i, spread over the sample.
func (w *World) thread(i int) dataset.ThreadRef {
	return w.m.Threads[(i*7919)%len(w.m.Threads)]
}

func (w *World) agentFor(i int) agent { return w.agents[i%len(w.agents)] }

func (w *World) fixtureFor(i int) fixture { return w.fixtures[i%len(w.fixtures)] }
