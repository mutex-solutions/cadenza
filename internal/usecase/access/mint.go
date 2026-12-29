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
	m := mintAttempt{started: s.newSessions, machine: machine, in: in, agent: agent, external: ext, key: key, now: now}
	err := s.store.InTx(ctx, func(r Repo) error { return m.attempt(ctx, r) })
	if kernel.Is(err, kernel.KindConflict) {
		err = kernel.Conflict("another request minted a session key for this agent session at the same time").
			WithFix("run the command again")
	}
	out := m.out
	if err != nil {
		if m.refund != nil {
			m.refund()
		}
		out = SessionKeyOutput{}
	}
	call.out, call.err = out, err
	close(call.done)
	return out, err
}

// Limits for the sessions one machine starts: far above what a hundred agents
// at work need. A session in use that asks for its key again counts against
// neither; one unused for SessionKeyIdleTTL counts like a new one.
const (
	sessionsPerMinute = 300
	maxLiveSessions   = 20_000 // not ended, and used in the last SessionKeyIdleTTL
)

// mintAttempt is one MintSessionKey transaction; its out is the session it
// returned.
type mintAttempt struct {
	started  *attempts
	refund   func() // Only a new session whose transaction commits counts.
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
		if !as.Usable(m.now) {
			if err := m.wake(ctx, r); err != nil {
				return err
			}
		}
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
	before, err := m.before(ctx, r)
	if err != nil {
		return err
	}
	if before.Revoked {
		return errSessionRevoked()
	}
	if err := m.room(before.Live); err != nil {
		return err
	}
	as = &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: m.machine.Owner, MachineID: m.machine.MachineID, Agent: m.agent,
		ExternalID: m.external, Cwd: clip(m.in.Cwd, 512), Repo: clip(m.in.Repo, 512), KeyHash: kernel.HashSecret(m.key),
		CreatedAt: m.now, LastUsedAt: m.now}
	m.out = SessionKeyOutput{SessionID: as.ID, SessionKey: m.key}
	return r.CreateAgentSession(ctx, as)
}

// wake refuses an idle session where a new one would be refused. Its key has
// stopped working already, and it stays as it is.
func (m *mintAttempt) wake(ctx context.Context, r Repo) error {
	before, err := m.before(ctx, r)
	if err != nil {
		return err
	}
	return m.room(before.Live)
}

func (m *mintAttempt) before(ctx context.Context, r Repo) (BeforeNewSession, error) {
	return r.BeforeNewSession(ctx, m.machine.MachineID, m.agent, m.external, m.now.Add(-accessdomain.SessionKeyIdleTTL))
}

// room refuses one more session on a machine that started too many this
// minute, or has too many live ones.
func (m *mintAttempt) room(live int) error {
	refund, ok := m.started.take(m.machine.MachineID, sessionsPerMinute)
	if !ok {
		return kernel.RateLimited(m.started.left(m.machine.MachineID))
	}
	m.refund = refund
	if live >= maxLiveSessions {
		return kernel.Forbidden("this computer has %d agent sessions in use, the most allowed", live).
			WithFix("end sessions you no longer need in Settings, or go on in one that exists")
	}
	return nil
}
