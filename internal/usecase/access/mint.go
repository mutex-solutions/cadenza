package access

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// MintSessionKey gives an agent session a key. The same agent session id
// always maps to the same session, so resuming an agent keeps its threads; a
// new key replaces the old one. A session the person revoked gets none until
// the machine is paired again. Concurrent mints for one session share the
// first key instead of replacing each other.
func (s *Service) MintSessionKey(ctx context.Context, machine *accessdomain.Principal, in SessionKeyInput) (SessionKeyOutput, error) {
	if machine.Role != accessdomain.RoleMachine {
		return SessionKeyOutput{}, kernel.Forbidden("only a machine key can create session keys")
	}
	agent := strings.ToLower(clip(strings.TrimSpace(in.Agent), 32))
	ext := clip(strings.TrimSpace(in.AgentSessionID), 128)
	if agent == "" || ext == "" {
		return SessionKeyOutput{}, kernel.Invalid("agent and agent_session_id are required").
			WithFix("pass --session <id>, or run cadenza inside an agent that sets its session id")
	}
	group := mintKey{owner: machine.Owner, machineID: machine.MachineID, agent: agent, external: ext}
	call, leader := s.mints.join(group)
	if !leader {
		select {
		case <-call.done:
			return call.out, call.err
		case <-ctx.Done():
			return SessionKeyOutput{}, ctx.Err()
		}
	}
	defer s.mints.leave(group, call)
	key := kernel.NewSecret(accessdomain.PrefixSession)
	now := s.clock.Now()
	m := mintAttempt{machine: machine, in: in, agent: agent, external: ext, key: key, now: now}
	err := s.store.InTx(ctx, func(r Repo) error { return m.attempt(ctx, r) })
	if kernel.Is(err, kernel.KindConflict) {
		err = kernel.Conflict("another request minted a session key for this agent session at the same time").
			WithFix("run the command again")
	}
	out := m.out
	if err != nil {
		out = SessionKeyOutput{}
	}
	call.out, call.err = out, err
	close(call.done)
	return out, err
}

// mintAttempt is one MintSessionKey transaction; its out is the session it
// returned.
type mintAttempt struct {
	machine  *accessdomain.Principal
	in       SessionKeyInput
	agent    string
	external string
	key      string
	now      time.Time
	out      SessionKeyOutput
}

func (m *mintAttempt) attempt(ctx context.Context, r Repo) error {
	// The machine may have been removed since its key was checked: under its
	// lock, a removal either shows here or waits and revokes this session.
	if err := r.LockRequests(ctx, m.machine.Owner, m.machine.MachineID); err != nil {
		return err
	}
	mach, err := r.GetMachine(ctx, m.machine.Owner, m.machine.MachineID)
	if err != nil {
		return err
	}
	if mach.Removed() {
		return errMachineRemoved()
	}
	as, err := r.GetAgentSessionByExternal(ctx, m.machine.MachineID, m.agent, m.external)
	switch {
	case err == nil:
		// A revoke committed since the read leaves nothing to rekey.
		ok, err := r.RekeyAgentSession(ctx, Rekey{SessionID: as.ID, KeyHash: kernel.HashSecret(m.key), Cwd: clip(m.in.Cwd, 512),
			Repo: clip(m.in.Repo, 512), At: m.now})
		if err != nil || ok {
			m.out = SessionKeyOutput{SessionID: as.ID, SessionKey: m.key}
			return err
		}
		return errSessionRevoked()
	case !kernel.Is(err, kernel.KindNotFound):
		return err
	}
	// The machine key must not undo a revoke: the agent session id stays
	// refused on this machine, and pairing again gives a new machine.
	revoked, err := r.AgentSessionRevoked(ctx, m.machine.MachineID, m.agent, m.external)
	if err != nil {
		return err
	}
	if revoked {
		return errSessionRevoked()
	}
	as = &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: m.machine.Owner, MachineID: m.machine.MachineID, Agent: m.agent,
		ExternalID: m.external, Cwd: clip(m.in.Cwd, 512), Repo: clip(m.in.Repo, 512), KeyHash: kernel.HashSecret(m.key),
		CreatedAt: m.now, LastUsedAt: m.now}
	m.out = SessionKeyOutput{SessionID: as.ID, SessionKey: m.key}
	return r.CreateAgentSession(ctx, as)
}
