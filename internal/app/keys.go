package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// agentKeysVar lets people have an agent's program use a key without giving
// the agent the key. Whoever runs the server decides it.
const agentKeysVar = "CADENZA_AGENT_KEYS"

// agentKeys is whether this server has it on: only when it is set to on and
// everybody reaches the server over HTTPS, for a key would cross the network.
// Only the word on does it, unlike other settings: nobody gets it by chance.
func agentKeys(set, publicURL string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(set)) {
	case "", "off":
		return false, nil
	case "on":
		return keywire.CanonicalHTTPS(publicURL), nil
	default:
		return false, fmt.Errorf("%s must be on or off", agentKeysVar)
	}
}

const (
	// purgeKeysEvery is how often requests that are over lose their sealed
	// keys, and old ones go.
	purgeKeysEvery = time.Minute
	// settleKeysFor is how long a start may take to settle what was open.
	settleKeysFor = time.Minute
)

// keyJobs is what a running server does about keys besides answering calls.
type keyJobs struct {
	// Reconcile runs at every start, before the first request, also while
	// the switch is off: what was left open must not stay open.
	Reconcile func(ctx context.Context, on bool) error
	// PurgeHistory is also used by the hourly sweep when the loops are off.
	PurgeHistory func(context.Context, time.Time) (int, error)
	// Loops run while the server serves, only while the switch is on. Each
	// returns once ctx ended and nothing of it uses the storage any more.
	Loops []func(ctx context.Context)
}

// keyParts are the calls and the jobs.
type keyParts struct {
	calls httpapi.KeyCalls
	jobs  keyJobs
}

// newKeyParts are the real ones, over this server's storage and phones.
func (s *Server) newKeyParts() keyParts {
	deps := keyuse.Deps{Store: s.store.Keys(), Clock: kernel.SystemClock{}, Server: s.cfg.PublicURL}
	var jobs keyJobs
	if s.cfg.AgentKeys {
		push := keyuse.NewPhonePush(s.notify, s.log)
		deps.Push = push
		jobs.Loops = append(jobs.Loops, push.Run)
	}
	svc := keyuse.NewService(deps)
	jobs.Reconcile = func(ctx context.Context, on bool) error { return svc.Reconcile(ctx, time.Now(), on) }
	if !s.cfg.AgentKeys {
		jobs.PurgeHistory = svc.PurgeHistory
		return keyParts{jobs: jobs}
	}
	jobs.Loops = append(jobs.Loops, func(ctx context.Context) { s.purgeKeys(ctx, svc.Purge) })
	return keyParts{calls: httpapi.NewKeyCalls(svc), jobs: jobs}
}

// connectKeys mounts the calls, before serving, if the switch is on.
func (s *Server) connectKeys(p keyParts) {
	s.keys = p.jobs
	if s.cfg.AgentKeys {
		s.api.MountKeys(p.calls)
	}
}

// reconcileKeys settles what the last run left open, also when the server is
// told to stop meanwhile: that is no failed start.
func (s *Server) reconcileKeys(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleKeysFor)
	defer cancel()
	if err := s.keys.Reconcile(ctx, s.cfg.AgentKeys); err != nil {
		return fmt.Errorf("the open requests for keys can't be settled: %w", err)
	}
	return nil
}

// keyLoops are the loops of a server that has the switch on.
func (s *Server) keyLoops() []func(context.Context) {
	if !s.cfg.AgentKeys {
		return nil
	}
	return s.keys.Loops
}

// purgeKeys purges now and every minute until ctx ends. What fails is tried
// again the next time.
func (s *Server) purgeKeys(ctx context.Context, purge func(ctx context.Context, now time.Time) (int, error)) {
	t := time.NewTicker(purgeKeysEvery)
	defer t.Stop()
	for ctx.Err() == nil {
		s.purgeKeysOnce(ctx, purge)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) purgeKeysOnce(ctx context.Context, purge func(context.Context, time.Time) (int, error)) {
	n, err := purge(ctx, time.Now())
	switch {
	case ctx.Err() != nil:
		return
	case err != nil:
		s.log.Warn("purging requests for keys failed", "error", err)
	case n > 0:
		s.log.Info("deleted old requests for keys", "count", n)
	}
}
