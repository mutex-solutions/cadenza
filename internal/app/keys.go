package app

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// agentKeysVar switches on the unfinished work of letting an agent's program
// use a key without giving the agent the key.
const agentKeysVar = "CADENZA_AGENT_KEYS"

// agentKeys is whether this server has it on: only when it is set to on and
// everybody reaches the server over HTTPS, for a key would cross the network.
func agentKeys(set, publicURL string) (bool, error) {
	_, on, err := parseOnOff(agentKeysVar, set)
	return on && keywire.CanonicalHTTPS(publicURL), err
}

// keyJobs is what a running server does about keys besides answering calls.
type keyJobs struct {
	// Reconcile runs at every start, before the first request, also while
	// the switch is off: what was left open must not stay open.
	Reconcile func(ctx context.Context, on bool) error
	// Purge runs while the server serves, only while the switch is on.
	Purge func(ctx context.Context)
}

// keyParts are the calls and the jobs. The zero value refuses every call and
// has no jobs.
type keyParts struct {
	calls httpapi.KeyCalls
	jobs  keyJobs
}

// connectKeys mounts the calls, before serving, if the switch is on.
func (s *Server) connectKeys(p keyParts) {
	s.keys = p.jobs
	if s.cfg.AgentKeys {
		s.api.MountKeys(p.calls)
	}
}

// reconcileKeys settles what the last run left open.
func (s *Server) reconcileKeys(ctx context.Context) error {
	if s.keys.Reconcile == nil {
		return nil
	}
	return s.keys.Reconcile(ctx, s.cfg.AgentKeys)
}

func (s *Server) purgesKeys() bool { return s.cfg.AgentKeys && s.keys.Purge != nil }
