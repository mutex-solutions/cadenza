package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// These tests replay, one step at a time, the interleavings that only real
// concurrency produces (and only on Postgres; SQLite runs one writer at a
// time): a use case reads a row, the owner ends what it names and commits,
// then the use case writes. The write must not undo the end.

// staleAccess is an access store that runs afterRead once, right after the
// first read of the kind named by on: the caller then holds a copy from
// before afterRead's change, as if that change committed just after its read.
type staleAccess struct {
	access.Store
	on        string // "session", "machine" or "machine-key"
	afterRead *func()
}

func (s staleAccess) fire(kind string) {
	if f := *s.afterRead; f != nil && kind == s.on {
		*s.afterRead = nil
		f()
	}
}

func (s staleAccess) GetAgentSessionByKeyHash(ctx context.Context, h string) (*accessdomain.AgentSession, error) {
	as, err := s.Store.GetAgentSessionByKeyHash(ctx, h)
	s.fire("session")
	return as, err
}

func (s staleAccess) GetMachine(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.Machine, error) {
	m, err := s.Store.GetMachine(ctx, owner, id)
	s.fire("machine")
	return m, err
}

func (s staleAccess) GetMachineByKeyHash(ctx context.Context, h string) (*accessdomain.Machine, error) {
	m, err := s.Store.GetMachineByKeyHash(ctx, h)
	s.fire("machine-key")
	return m, err
}

// testMintStale mints with a machine key checked just before the owner
// removed the machine: no key comes out and no session is left live.
func testMintStale(t *testing.T, s Store) {
	svc := access.NewService(s.Access(), kernel.NewFakeClock(t0), eventlog.NewBus(0))
	mID, mKey, sID, _ := keyed(t, s)
	machine, err := svc.Authenticate(ctx, mKey)
	must(t, err)
	must(t, svc.RemoveMachine(ctx, owner, mID))
	for _, ext := range []string{sID, "new-session"} {
		out, err := svc.MintSessionKey(ctx, machine, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: ext})
		if !kernel.Is(err, kernel.KindUnauthorized) || out.SessionKey != "" {
			t.Fatalf("a removed machine minted for %s: %+v %v", ext, out, err)
		}
		_, err = s.Access().GetAgentSessionByExternal(ctx, mID, "claude-code", ext)
		wantNotFound(t, err)
	}
}

// keyed stores a machine and a claude-code session, both last used at t0,
// with keys, and returns the machine's and the session's ids and keys. The
// session's agent session id is its id.
func keyed(t *testing.T, s Store) (mID, mKey, sID, sKey string) {
	t.Helper()
	mKey, sKey = kernel.NewSecret(accessdomain.PrefixMachine), kernel.NewSecret(accessdomain.PrefixSession)
	m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: owner, Name: "vm", KeyHash: kernel.HashSecret(mKey), CreatedAt: t0, LastSeenAt: t0}
	must(t, s.Access().CreateMachine(ctx, m))
	id := kernel.NewID("s")
	as := &accessdomain.AgentSession{ID: id, Owner: owner, MachineID: m.ID, Agent: "claude-code", ExternalID: id,
		KeyHash: kernel.HashSecret(sKey), CreatedAt: t0, LastUsedAt: t0}
	must(t, s.Access().CreateAgentSession(ctx, as))
	return m.ID, mKey, as.ID, sKey
}

// A key used as the owner revokes its session or removes its machine: the
// last-used touch it writes after reading the session or machine never
// brings the revoked session or the removed machine back, and the key stops
// working.
func testTouchKeepsEnds(t *testing.T, s Store) {
	for _, c := range []struct {
		name, on string
		session  bool // authenticate with the session's key, else the machine's
		remove   bool // remove the machine, else revoke the session
	}{
		{"session touch, revoke", "session", true, false},
		{"session's machine touch, remove", "machine", true, true},
		{"machine touch, remove", "machine-key", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			clock := kernel.NewFakeClock(t0.Add(2 * time.Minute)) // past the touch interval
			owners := access.NewService(s.Access(), clock, eventlog.NewBus(0))
			mID, mKey, sID, sKey := keyed(t, s)
			end := func() {
				if c.remove {
					must(t, owners.RemoveMachine(ctx, owner, mID))
				} else {
					must(t, owners.RevokeSession(ctx, owner, sID))
				}
			}
			agents := access.NewService(staleAccess{Store: s.Access(), on: c.on, afterRead: &end}, clock, eventlog.NewBus(0))
			key := mKey
			if c.session {
				key = sKey
			}
			_, _ = agents.Authenticate(ctx, key) // read before the end: either answer is fine
			if _, err := owners.Authenticate(ctx, key); !kernel.Is(err, kernel.KindUnauthorized) {
				t.Fatalf("the key works after the end: %v", err)
			}
			wantEnded(t, s, mID, sID, c.remove)
		})
	}
}

// wantEnded checks that the session is revoked, and with remove that its
// machine is removed.
func wantEnded(t *testing.T, s Store, mID, sID string, remove bool) {
	t.Helper()
	if remove {
		m, err := s.Access().GetMachine(ctx, owner, mID)
		if err != nil || !m.Removed() {
			t.Fatalf("machine %s came back: %+v %v", mID, m, err)
		}
	}
	as, err := s.Access().GetAgentSession(ctx, owner, sID)
	if err != nil || as.RevokedAt == nil {
		t.Fatalf("session %s came back: %+v %v", sID, as, err)
	}
}

// stalePerms is a permission store whose transactions read every request
// as open: the copy a decision read before another decision, or a revoke,
// closed it and committed.
type stalePerms struct{ permission.Store }

func (s stalePerms) InTx(ctx context.Context, fn func(permission.Repo) error) error {
	return s.Store.InTx(ctx, func(r permission.Repo) error { return fn(staleRequests{r}) })
}

type staleRequests struct{ permission.Repo }

func (r staleRequests) GetRequest(ctx context.Context, owner kernel.OwnerID, id string) (*permission.Request, error) {
	x, err := r.Repo.GetRequest(ctx, owner, id)
	if err == nil {
		x.Status, x.DecidedAt = permissiondomain.RequestOpen, nil
	}
	return x, err
}

// A decision that read the request before another decision or a revoke
// closed it gets a Conflict and leaves no grant: an allow after a deny, and
// an allow for the machine or a deny after the session's revoke closed the
// request.
func testDecideStale(t *testing.T, s Store) {
	revoke := func(_ *permission.Service, a *access.Service, _, sID string) error {
		return a.RevokeSession(ctx, owner, sID)
	}
	for _, c := range []struct {
		name, decision, status string
		first                  func(perms *permission.Service, acc *access.Service, reqID, sID string) error
	}{
		{"allow after deny", permissiondomain.DecisionAllowSession, permissiondomain.RequestDenied,
			func(p *permission.Service, _ *access.Service, reqID, _ string) error {
				return p.DecideRequest(ctx, owner, reqID, permissiondomain.DecisionDeny)
			}},
		{"allow machine after revoke", permissiondomain.DecisionAllow, permissiondomain.RequestExpired, revoke},
		{"deny after revoke", permissiondomain.DecisionDeny, permissiondomain.RequestExpired, revoke},
	} {
		t.Run(c.name, func(t *testing.T) {
			clock, bus := kernel.NewFakeClock(t0), eventlog.NewBus(0)
			acc := access.NewService(s.Access(), clock, bus)
			perms := permission.NewService(permission.Deps{Store: s.Permission(), Clock: clock, Publisher: bus})
			late := permission.NewService(permission.Deps{Store: stalePerms{s.Permission()}, Clock: clock, Publisher: bus})
			mID, _, sID, _ := keyed(t, s)
			req, err := permission.NewRequest(permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: sID}, "t_"+sID, "", false, t0)
			must(t, err)
			requestTarget(t, s, req.ArtifactID)
			must(t, s.Permission().CreateRequest(ctx, req))
			must(t, c.first(perms, acc, req.ID, sID))
			if err := late.DecideRequest(ctx, owner, req.ID, c.decision); !kernel.Is(err, kernel.KindConflict) {
				t.Fatalf("a decision on a closed request: %v", err)
			}
			got, err := s.Permission().GetRequest(ctx, owner, req.ID)
			must(t, err)
			gs, err := s.Permission().ListGrants(ctx, owner, req.ArtifactID)
			must(t, err)
			if got.Status != c.status || len(gs) != 0 {
				t.Fatalf("request %s, grants %+v", got.Status, gs)
			}
		})
	}
}
