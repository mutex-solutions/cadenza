package access

import (
	"context"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// Service implements access's use cases.
type Service struct {
	store Store
	clock kernel.Clock
	pub   Publisher
	gate  Gate
	// local is the fallback Local mode for tests that call EnableLocalMode
	// without UseLocalMode; liveLocal is the server's effective mode when
	// set. consoleHash is the server console's key.
	local       bool
	liveLocal   func() bool
	consoleHash string
	// setupHash is the first-run setup token's hash (NewSetupToken); nil
	// once setup used it (EndSetup) or before one was made.
	setupHash atomic.Pointer[string]
	// guesses counts each account's wrong pairing and device codes.
	guesses *attempts
	// listed counts the pairings each private address put in the waiting
	// list within one pairing lifetime.
	listed *attempts
	// mints shares one key mint across concurrent callers for one session.
	mints *mintGroups
}

// Gate says whether an account may use the server at all, and in what role
// (package account). Suspended is asked on every request, so it answers from
// memory; Role is asked on every person's request.
type Gate interface {
	Suspended(owner kernel.OwnerID) bool
	Role(ctx context.Context, owner kernel.OwnerID) (string, error)
	// Public reports whether the server is in Public mode.
	Public() bool
}

// UseGate makes every credential of a suspended account stop working.
func (s *Service) UseGate(g Gate) { s.gate = g }

// checkGate refuses a suspended account's credentials.
func (s *Service) checkGate(owner kernel.OwnerID) error {
	if s.gate != nil && s.gate.Suspended(owner) {
		return kernel.Forbidden("this account is suspended").WithFix("ask the server's admins")
	}
	return nil
}

// person is the principal of a person signed in to account owner, in their
// account's role. With no gate (tests of this package alone) the person is a
// member.
func (s *Service) person(ctx context.Context, owner kernel.OwnerID) (*accessdomain.Principal, error) {
	if s.gate == nil {
		return &accessdomain.Principal{Role: accessdomain.RoleMember, Owner: owner}, nil
	}
	role, err := s.gate.Role(ctx, owner)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("this account no longer exists").WithFix("sign in again")
	}
	if err != nil {
		return nil, err
	}
	return &accessdomain.Principal{Role: accessdomain.PersonRole(role), Owner: owner}, nil
}

// NewService returns the access service over its ports.
func NewService(store Store, clock kernel.Clock, pub Publisher) *Service {
	return &Service{store: store, clock: clock, pub: pub, guesses: newAttempts(clock), listed: newAttempts(clock), mints: newMintGroups()}
}

// HasOwner reports whether first-run setup is done.
func (s *Service) HasOwner(ctx context.Context) (bool, error) {
	_, err := s.store.GetOwner(ctx)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil, err
}

// OwnerAlreadySet is the Conflict error when an owner exists already.
func OwnerAlreadySet() error {
	return kernel.Conflict("the owner password is already set").
		WithFix("log in, or reset it with `cadenza-server owner reset-password`")
}

// Setup creates the owner with a password. It fails once an owner exists, so
// it is only usable on a fresh server. Its transaction inserts the singleton
// owner before the account, so concurrent setups cannot both win.
func (s *Service) Setup(ctx context.Context, password string) error {
	if err := CheckPasswordRules(password); err != nil {
		return err
	}
	hash := HashPassword(password)
	return s.store.InTx(ctx, func(r Repo) error {
		if _, err := r.GetOwner(ctx); err == nil {
			return OwnerAlreadySet()
		} else if !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		return s.newOwner(ctx, r, hash)
	})
}

// newOwner makes the first account: the password owner and its account
// with the owner role (package account reads it). The singleton owner id is
// the primary key, so a concurrent insert fails with a Conflict and rolls
// back this transaction, account included.
func (s *Service) newOwner(ctx context.Context, r Repo, hash string) error {
	now := s.clock.Now()
	o := &accessdomain.Owner{ID: accessdomain.SingletonOwnerID, PasswordHash: hash, CreatedAt: now}
	if err := r.CreateOwner(ctx, o); err != nil {
		return err
	}
	return r.CreateSigninAccount(ctx, &Account{ID: o.ID, Role: AccountOwner, CreatedAt: now})
}

// ResetPassword replaces the owner password, or creates the owner. It is only
// reachable from the server's own command line.
func (s *Service) ResetPassword(ctx context.Context, password string) error {
	if err := CheckPasswordRules(password); err != nil {
		return err
	}
	hash := HashPassword(password)
	return s.store.InTx(ctx, func(r Repo) error {
		o, err := r.GetOwner(ctx)
		if kernel.Is(err, kernel.KindNotFound) {
			return s.newOwner(ctx, r, hash)
		}
		if err != nil {
			return err
		}
		return r.UpdateOwnerPassword(ctx, o.ID, hash)
	})
}

// Authenticate resolves any Cadenza credential to a Principal.
func (s *Service) Authenticate(ctx context.Context, token string) (*accessdomain.Principal, error) {
	switch {
	case strings.HasPrefix(token, accessdomain.PrefixWebSession), strings.HasPrefix(token, accessdomain.PrefixAppAccess):
		return s.authDevice(ctx, token)
	case strings.HasPrefix(token, accessdomain.PrefixMachine):
		return s.authMachine(ctx, token)
	case strings.HasPrefix(token, accessdomain.PrefixSession):
		return s.authSession(ctx, token)
	case strings.HasPrefix(token, PrefixConsole):
		return s.authConsole(ctx, token)
	}
	return nil, kernel.Unauthorized("not a Cadenza key")
}

// authWeb resolves a session of a device approved in Local mode (web_sessions).
func (s *Service) authWeb(ctx context.Context, token string) (*accessdomain.Principal, error) {
	ws, err := s.store.GetWebSession(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("logged out").WithFix("log in again")
	}
	if err != nil {
		return nil, err
	}
	if !s.clock.Now().Before(ws.ExpiresAt) {
		return nil, kernel.Unauthorized("your login expired").WithFix("log in again")
	}
	if err := s.checkGate(ws.Owner); err != nil {
		return nil, err
	}
	if ws.DeviceID != "" {
		if err := s.checkDevice(ctx, ws.DeviceID); err != nil {
			return nil, err
		}
	}
	p, err := s.person(ctx, ws.Owner)
	if err != nil {
		return nil, err
	}
	p.WebSession = ws.TokenHash
	return p, nil
}

func (s *Service) authMachine(ctx context.Context, token string) (*accessdomain.Principal, error) {
	m, err := s.store.GetMachineByKeyHash(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("this machine is not paired").WithFix("run `cadenza login <server-url>`")
	}
	if err != nil {
		return nil, err
	}
	if m.Removed() {
		return nil, kernel.Unauthorized("this machine was removed").WithFix("run `cadenza login <server-url>` to pair it again")
	}
	if err := s.checkGate(m.Owner); err != nil {
		return nil, err
	}
	if err := s.touchMachine(ctx, m); err != nil {
		return nil, err
	}
	return &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: m.Owner, MachineID: m.ID, MachineName: m.Name}, nil
}

func (s *Service) authSession(ctx context.Context, token string) (*accessdomain.Principal, error) {
	as, err := s.store.GetAgentSessionByKeyHash(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("unknown session key")
	}
	if err != nil {
		return nil, err
	}
	if err := s.checkGate(as.Owner); err != nil {
		return nil, err
	}
	now := s.clock.Now()
	if !as.Usable(now) {
		return nil, kernel.Unauthorized("this session key expired or was revoked").WithFix("run the command again; cadenza gets a new key automatically")
	}
	m, err := s.store.GetMachine(ctx, as.Owner, as.MachineID)
	if err != nil {
		return nil, err
	}
	if m.Removed() {
		return nil, kernel.Unauthorized("this machine was removed").WithFix("run `cadenza login <server-url>` to pair it again")
	}
	if now.Sub(as.LastUsedAt) >= accessdomain.TouchEvery {
		if err := s.store.TouchAgentSession(ctx, as.ID, now); err != nil {
			return nil, err
		}
	}
	if err := s.touchMachine(ctx, m); err != nil {
		return nil, err
	}
	return &accessdomain.Principal{Role: accessdomain.RoleSession, Owner: as.Owner, MachineID: m.ID, MachineName: m.Name, SessionID: as.ID, Agent: as.Agent}, nil
}

// touchMachine records that m was seen, at most once a minute. Like the
// session's touch it writes only that column, never m as read, which may be
// older than a removal.
func (s *Service) touchMachine(ctx context.Context, m *accessdomain.Machine) error {
	now := s.clock.Now()
	if now.Sub(m.LastSeenAt) < accessdomain.TouchEvery {
		return nil
	}
	return s.store.TouchMachine(ctx, m.ID, now)
}

// PairStart begins pairing. The code is shown to the person at the machine;
// the secret stays with the CLI and proves it started this pairing. Only
// pairings from a private origin appear in the one-click waiting list, at
// most listedPerSource per address per pairing lifetime, so one host on the
// network cannot push the real machine off the list. Others still pair when
// their code is typed in.
func (s *Service) PairStart(ctx context.Context, hostname string, origin PairOrigin) (PairStartOutput, error) {
	hostname = clip(strings.TrimSpace(hostname), 64)
	privateOrigin := origin.Private && s.listPairingFrom(origin.Addr)
	secret := kernel.NewSecret("")
	now := s.clock.Now()
	p := &accessdomain.Pairing{
		ID: kernel.NewID("pr"), Code: accessdomain.NewPairingCode(), SecretHash: kernel.HashSecret(secret),
		Hostname: hostname, Status: accessdomain.PairingPending, PrivateOrigin: privateOrigin,
		CreatedAt: now, ExpiresAt: now.Add(accessdomain.PairingTTL),
	}
	if err := s.store.CreatePairing(ctx, p); err != nil {
		return PairStartOutput{}, err
	}
	return PairStartOutput{PairID: p.ID, Code: p.Code, Secret: secret, Expires: kernel.Millis(p.ExpiresAt)}, nil
}

// listedPerSource caps the waiting-list rows one address can add per
// pairing lifetime (attemptWindow equals accessdomain.PairingTTL).
const listedPerSource = 3

// listPairingFrom counts one waiting-list row for addr, or reports false once
// addr has used its share.
func (s *Service) listPairingFrom(addr string) bool {
	key := "pair-listed:" + sourceKey(addr)
	if s.listed.over(key, listedPerSource) {
		return false
	}
	s.listed.add(key)
	return true
}

// sourceKey groups an address with its neighbours: IPv6 hosts pick any
// address in their /64, so the whole /64 counts as one source.
func sourceKey(addr string) string {
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return addr
	}
	ip = ip.Unmap()
	if ip.Is4() {
		return ip.String()
	}
	return netip.PrefixFrom(ip, 64).Masked().String()
}

// PendingPairings lists the machines waiting for approval whose codes have
// not expired and whose pairing started on the local network. Public mode has
// no "on this network" list. This is the only place pairing codes are read in
// bulk; they never go on the local network.
func (s *Service) PendingPairings(ctx context.Context) (PendingPairingList, error) {
	if s.gate != nil && s.gate.Public() {
		return PendingPairingList{Pending: make([]PendingPairing, 0)}, nil
	}
	rows, err := s.store.ListPendingPairings(ctx, s.clock.Now())
	if err != nil {
		return PendingPairingList{}, err
	}
	out := PendingPairingList{Pending: make([]PendingPairing, 0, len(rows))}
	for _, p := range rows {
		// A pending pairing stores one suggested name in Hostname; Name carries
		// it too until approval sets the final machine name.
		name := p.MachineName
		if name == "" {
			name = p.Hostname
		}
		out.Pending = append(out.Pending, PendingPairing{ID: p.ID, Code: p.Code, Name: name, Hostname: p.Hostname,
			ExpiresAt: kernel.Millis(p.ExpiresAt)})
	}
	return out, nil
}

// PairApprove is the owner accepting a code typed into the app.
func (s *Service) PairApprove(ctx context.Context, owner kernel.OwnerID, code, name string) (PairApproveOutput, error) {
	code = accessdomain.NormalizeCode(code)
	if err := s.checkGuesses(owner); err != nil {
		return PairApproveOutput{}, err
	}
	var out PairApproveOutput
	batch := s.pub.Batch()
	err := eventlog.InTx(ctx, batch, s.store.InTx, func(r Repo) error {
		p, err := r.GetPendingPairingByCode(ctx, code)
		if kernel.Is(err, kernel.KindNotFound) {
			return kernel.NotFound("no pending pairing with code %s", code).WithFix("check the code shown by `cadenza login`; codes last 10 minutes")
		}
		if err != nil {
			return err
		}
		now := s.clock.Now()
		if p.Expired(now) {
			return kernel.Conflict("code %s expired", code).WithFix("run `cadenza login` again for a new code")
		}
		name = clip(strings.TrimSpace(name), 64)
		if name == "" {
			name = p.Hostname
		}
		if name == "" {
			name = "machine"
		}
		m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: owner, Name: name, CreatedAt: now, LastSeenAt: now,
			// Placeholder hash until the machine claims its key; no key matches it.
			KeyHash: "unclaimed:" + p.ID}
		if err := r.CreateMachine(ctx, m); err != nil {
			return err
		}
		p.Status, p.Owner, p.MachineID, p.MachineName = accessdomain.PairingApproved, owner, m.ID, m.Name
		if err := r.UpdatePairing(ctx, p, accessdomain.PairingPending); err != nil {
			return err
		}
		if _, err := batch.Append(ctx, r, eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventMachineChanged, RefID: m.ID, At: now}); err != nil {
			return err
		}
		out = PairApproveOutput{MachineID: m.ID, Name: m.Name}
		return nil
	})
	return out, s.wrongCode(owner, err)
}

// PairPoll is the CLI checking on its pairing. The machine key is returned on
// the first poll after approval and never again.
func (s *Service) PairPoll(ctx context.Context, pairID, secret string) (PairPollOutput, error) {
	var out PairPollOutput
	err := s.store.InTx(ctx, func(r Repo) error {
		p, err := r.GetPairing(ctx, pairID)
		if err != nil {
			return err
		}
		if !kernel.SecretEqual(p.SecretHash, kernel.HashSecret(secret)) {
			return kernel.Forbidden("wrong pairing secret")
		}
		now := s.clock.Now()
		switch {
		case p.Status == accessdomain.PairingClaimed:
			return kernel.Conflict("this pairing was already used").WithFix("run `cadenza login` again")
		case p.Status == accessdomain.PairingPending && p.Expired(now):
			out.Status = PairExpired
			return nil
		case p.Status == accessdomain.PairingPending:
			out.Status = PairPending
			return nil
		}
		key := kernel.NewSecret(accessdomain.PrefixMachine)
		if err := r.SetMachineKey(ctx, p.Owner, p.MachineID, kernel.HashSecret(key)); err != nil {
			return err
		}
		p.Status = accessdomain.PairingClaimed
		if err := r.UpdatePairing(ctx, p, accessdomain.PairingApproved); err != nil {
			return err
		}
		out = PairPollOutput{Status: PairApproved, MachineID: p.MachineID, MachineName: p.MachineName, MachineKey: key}
		return nil
	})
	return out, err
}

// MintSessionKey gives an agent session a key. The same agent session id
// always maps to the same session, so resuming an agent keeps its threads; a
// new key replaces the old one. Concurrent mints for one session share the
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
	as, err := r.GetAgentSessionByExternal(ctx, m.machine.MachineID, m.agent, m.external)
	switch {
	case err == nil:
		// A revoke committed since the read leaves nothing to rekey: the
		// agent gets a new session, as after any revoke.
		ok, err := r.RekeyAgentSession(ctx, Rekey{SessionID: as.ID, KeyHash: kernel.HashSecret(m.key), Cwd: clip(m.in.Cwd, 512),
			Repo: clip(m.in.Repo, 512), At: m.now})
		if err != nil || ok {
			m.out = SessionKeyOutput{SessionID: as.ID, SessionKey: m.key}
			return err
		}
	case !kernel.Is(err, kernel.KindNotFound):
		return err
	}
	as = &accessdomain.AgentSession{ID: kernel.NewID("s"), Owner: m.machine.Owner, MachineID: m.machine.MachineID, Agent: m.agent,
		ExternalID: m.external, Cwd: clip(m.in.Cwd, 512), Repo: clip(m.in.Repo, 512), KeyHash: kernel.HashSecret(m.key),
		CreatedAt: m.now, LastUsedAt: m.now}
	m.out = SessionKeyOutput{SessionID: as.ID, SessionKey: m.key}
	return r.CreateAgentSession(ctx, as)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// Cut on a rune boundary.
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}
