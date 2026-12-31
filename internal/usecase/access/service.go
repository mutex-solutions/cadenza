package access

import (
	"cmp"
	"context"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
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
	// mints shares one key mint across concurrent callers for one session.
	mints *mintGroups
	// newSessions counts the agent sessions each machine started lately.
	newSessions *attempts
	// notices emails an account about a device signed in to it by code;
	// nil sends nothing.
	notices CodeNotices
}

// CodeNotices tells an account's owner, outside the app, that a device was
// signed in to it by code (Signin).
type CodeNotices interface {
	ApprovedByCode(ctx context.Context, n CodeApproval) error
}

// UseNotices makes a sign-in by code email the account.
func (s *Service) UseNotices(n CodeNotices) { s.notices = n }

// Gate says whether an account may use the server at all, and in what role
// (package account). Suspended is asked on every request, so it answers from
// memory; Me is asked on every person's request.
type Gate interface {
	Suspended(owner kernel.OwnerID) bool
	Me(ctx context.Context, owner kernel.OwnerID) (account.Me, error)
	// Public reports whether the server is in Public mode.
	Public() bool
}

// UseGate makes every credential of a suspended account stop working.
func (s *Service) UseGate(g Gate) { s.gate = g }

// checkGate refuses a suspended account's credentials.
func (s *Service) checkGate(owner kernel.OwnerID) error {
	if s.gate != nil && s.gate.Suspended(owner) {
		return errSuspended()
	}
	return nil
}

func errSuspended() error {
	return kernel.Forbidden("this account is suspended").WithFix("ask the server's admins")
}

// person is the principal of a person signed in to account owner, in their
// account's role. With no gate (tests of this package alone) the person is a
// member.
func (s *Service) person(ctx context.Context, owner kernel.OwnerID) (*accessdomain.Principal, error) {
	if s.gate == nil {
		return &accessdomain.Principal{Role: accessdomain.RoleMember, Owner: owner}, nil
	}
	me, err := s.gate.Me(ctx, owner)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, errAccountGone()
	}
	if err != nil {
		return nil, err
	}
	return &accessdomain.Principal{Role: accessdomain.PersonRole(me.Role), Owner: owner,
		Details: &accessdomain.PersonDetails{Name: me.Name, Email: me.Email, PendingEmail: me.PendingEmail}}, nil
}

func errAccountGone() error {
	return kernel.Unauthorized("this account no longer exists").WithFix("sign in again")
}

// NewService returns the access service over its ports.
func NewService(store Store, clock kernel.Clock, pub Publisher) *Service {
	return &Service{store: store, clock: clock, pub: pub, guesses: newAttempts(clock), mints: newMintGroups(),
		newSessions: newAttemptsPer(time.Minute, clock)}
}

// HasOwner reports whether first-run setup is done.
func (s *Service) HasOwner(ctx context.Context) (bool, error) {
	_, err := s.store.GetOwner(ctx)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil, err
}

// ResetPassword replaces the owner password, or creates the owner. It is only
// reachable from the server's own command line.
func (s *Service) ResetPassword(ctx context.Context, password string) error {
	if err := CheckPasswordRules(password); err != nil {
		return err
	}
	hash := HashPassword(password)
	batch := s.pub.Batch()
	return eventlog.InTx(ctx, batch, s.store.InTx, func(r Repo) error {
		o, err := r.GetOwner(ctx)
		if kernel.Is(err, kernel.KindNotFound) {
			return s.newOwner(ctx, r, hash, "")
		}
		if err != nil {
			return err
		}
		if err := r.LockOwner(ctx, o.ID); err != nil {
			return err
		}
		if err := r.UpdateOwnerPassword(ctx, o.ID, hash); err != nil {
			return err
		}
		return s.endOwnerAccess(ctx, r, batch, o.ID)
	})
}

// Authenticate resolves any Cadenza credential to a Principal.
func (s *Service) Authenticate(ctx context.Context, token string) (*accessdomain.Principal, error) {
	ctx, endSpan := tracework.Start(ctx, "permission.authenticate")
	defer endSpan()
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
	name := ""
	if ws.DeviceID != "" {
		if name, err = s.checkDevice(ctx, ws.DeviceID); err != nil {
			return nil, err
		}
	}
	p, err := s.person(ctx, ws.Owner)
	if err != nil {
		return nil, err
	}
	p.WebSession, p.WebDevice, p.ClientName = ws.TokenHash, ws.DeviceID, name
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
		return nil, errMachineRemoved()
	}
	if err := s.checkGate(m.Owner); err != nil {
		return nil, err
	}
	if m.Idle(s.clock.Now()) {
		return nil, errMachineIdle()
	}
	if err := s.touchMachine(ctx, m); err != nil {
		return nil, err
	}
	return &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: m.Owner, MachineID: m.ID, MachineName: m.Name}, nil
}

func (s *Service) authSession(ctx context.Context, token string) (*accessdomain.Principal, error) {
	as, m, err := s.store.GetAgentSessionByKeyHash(ctx, kernel.HashSecret(token))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, kernel.Unauthorized("unknown session key")
	}
	if err != nil {
		return nil, err
	}
	if err := s.checkGate(as.Owner); err != nil {
		return nil, err
	}
	// Removing a machine revokes its sessions: say what to do about that.
	if m.Removed() {
		return nil, errMachineRemoved()
	}
	now := s.clock.Now()
	if as.RevokedAt != nil {
		return nil, errSessionRevoked()
	}
	if !as.Usable(now) {
		return nil, kernel.Unauthorized("this session key expired").WithFix("run the command again; cadenza gets a new key automatically")
	}
	if m.Idle(now) {
		return nil, errMachineIdle()
	}
	if now.Sub(as.LastUsedAt) >= accessdomain.TouchEvery {
		if err := s.store.TouchAgentSession(ctx, as.ID, now); err != nil {
			return nil, err
		}
	}
	if err := s.touchMachine(ctx, m); err != nil {
		return nil, err
	}
	return &accessdomain.Principal{Role: accessdomain.RoleSession, Owner: as.Owner, MachineID: m.ID, MachineName: m.Name, SessionID: as.ID, ExternalID: as.ExternalID, Agent: as.Agent}, nil
}

// errSessionRevoked is a key, or a request for one, of an agent session the
// person revoked.
func errSessionRevoked() error {
	return kernel.Unauthorized("this agent session was revoked").
		WithFix("stop and tell the person: they revoked it in Settings → Devices, and it stays revoked. To carry on, they start a new agent session")
}

// errMachineRemoved is a key of a machine the person removed, or of one of
// its sessions.
func errMachineRemoved() error {
	return kernel.Unauthorized("this machine was removed").WithFix("run `cadenza login <server-url>` to pair it again")
}

// errMachineIdle is a machine key unused for accessdomain.MachineIdleTTL.
func errMachineIdle() error {
	return kernel.Unauthorized("this machine's key expired after 90 days without use").
		WithFix("run `cadenza login <server-url>` to pair it again")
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
// most listedPerSource live rows per source (an IPv4 address or IPv6 /64,
// stored hashed), counted exactly, so one host on the network cannot push
// the real machine off the list. Others still pair when their code is typed
// in.
func (s *Service) PairStart(ctx context.Context, hostname string, origin PairOrigin) (PairStartOutput, error) {
	hostname = clipName(hostname)
	secret := kernel.NewSecret("")
	now := s.clock.Now()
	p := &accessdomain.Pairing{
		ID: kernel.NewID("pr"), SecretHash: kernel.HashSecret(secret),
		Hostname: hostname, Status: accessdomain.PairingPending,
		CreatedAt: now, ExpiresAt: now.Add(accessdomain.PairingTTL),
	}
	err := s.store.InTx(ctx, func(r Repo) error {
		return storePairing(ctx, r, p, origin, accessdomain.NewPairingCode)
	})
	if err != nil {
		return PairStartOutput{}, err
	}
	return PairStartOutput{PairID: p.ID, Code: p.Code, Secret: secret, Expires: kernel.Millis(p.ExpiresAt)}, nil
}

func storePairing(ctx context.Context, r Repo, p *accessdomain.Pairing, origin PairOrigin, draw func() string) error {
	now := p.CreatedAt
	if err := r.LockPairings(ctx); err != nil {
		return err
	}
	if origin.Private {
		source := sourceHash(origin.Addr)
		n, err := r.CountListedPairingsFrom(ctx, source, now)
		if err != nil {
			return err
		}
		// A source with its share of live rows still pairs by code.
		if n < listedPerSource {
			p.PrivateOrigin, p.Source = true, source
		}
	}
	for range codeTries {
		p.Code = draw()
		n, err := r.CountLivePairings(ctx, p.Code, now)
		if err != nil {
			return err
		}
		if n == 0 {
			return r.CreatePairing(ctx, p)
		}
	}
	return kernel.Unavailable("too many machines are waiting to pair").WithFix("try again in a minute")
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
	for _, p := range fewerRowsFirst(rows) {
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
	guessed, err := s.takeGuess(owner)
	if err != nil {
		return PairApproveOutput{}, err
	}
	var out PairApproveOutput
	batch := s.pub.Batch()
	err = eventlog.InTx(ctx, batch, s.store.InTx, func(r Repo) error {
		// Deleting an account takes its lock too: it is gone here, or finds
		// this machine and removes it.
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		if err := r.LockPairings(ctx); err != nil {
			return err
		}
		now := s.clock.Now()
		n, err := r.CountLivePairings(ctx, code, now)
		if err != nil {
			return err
		}
		if n > 1 {
			return kernel.Conflict("more than one pairing has this code").WithFix("run `cadenza login` again for a new code")
		}
		p, err := r.GetPendingPairingByCode(ctx, code)
		if kernel.Is(err, kernel.KindNotFound) {
			return kernel.NotFound("no pending pairing with code %s", code).WithFix("check the code shown by `cadenza login`; codes last 10 minutes")
		}
		if err != nil {
			return err
		}
		if p.Expired(now) {
			return kernel.Conflict("code %s expired", code).WithFix("run `cadenza login` again for a new code")
		}
		if err := s.checkStillThere(ctx, r, owner); err != nil {
			return err
		}
		name, err = pairedName(ctx, r, owner, cmp.Or(clipName(name), p.Hostname, "machine"))
		if err != nil {
			return err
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
	return out, guessed(err)
}

// checkStillThere refuses an account that was deleted or suspended since the
// request came in. With no gate (tests of this package alone) there are no
// accounts to look for.
func (s *Service) checkStillThere(ctx context.Context, r Repo, owner kernel.OwnerID) error {
	if s.gate == nil {
		return nil
	}
	a, err := r.Account(ctx, owner)
	if kernel.Is(err, kernel.KindNotFound) {
		return errAccountGone()
	}
	if err == nil && a.Suspended {
		return errSuspended()
	}
	return err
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

// maxName is how many characters the name of a machine, device or passkey keeps.
const maxName = 64

// clipName is a name as it is kept: on one line and without signs nobody sees,
// since a program may suggest it and notifications show a machine's.
func clipName(name string) string {
	return kernel.ClipChars(textform.Compose(kernel.CleanName(kernel.SeenSigns(kernel.ShortName(name)))), maxName)
}

// clip keeps the first n bytes of s, for ids and paths.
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
