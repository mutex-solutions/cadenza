package storetest

import (
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

func testAccess(t *testing.T, s Store) {
	a := s.Access()
	_, err := a.GetOwner(ctx)
	wantNotFound(t, err)
	o := &accessdomain.Owner{ID: owner, PasswordHash: "h1", CreatedAt: t0, EmailSetup: true}
	must(t, a.CreateOwner(ctx, o))
	dup := &accessdomain.Owner{ID: owner, PasswordHash: "h2", CreatedAt: t0.Add(time.Minute)}
	if err := a.CreateOwner(ctx, dup); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a second owner must conflict and not overwrite: %v", err)
	}
	must(t, a.UpdateOwnerPassword(ctx, owner, "h2"))
	got, err := a.GetOwner(ctx)
	must(t, err)
	if got.ID != owner || got.PasswordHash != "h2" || !got.CreatedAt.Equal(t0) || !got.EmailSetup {
		t.Fatalf("owner = %+v (a new password keeps how the owner was made)", got)
	}
	must(t, a.CreateWebSession(ctx, &accessdomain.WebSession{TokenHash: "legacy", Owner: owner, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}))
	must(t, a.DeleteOwnerWebSessions(ctx, owner, t0))
	_, err = a.GetWebSession(ctx, "legacy")
	wantNotFound(t, err)
	testSignin(t, a)

	testMachineChanges(t, a)
	_, err = a.GetMachine(ctx, "o_other", "m_1")
	wantNotFound(t, err)
	m2 := &accessdomain.Machine{ID: "m_2", Owner: owner, Name: "alpha", KeyHash: "kh3", CreatedAt: t0, LastSeenAt: t0}
	must(t, a.CreateMachine(ctx, m2))
	as := &accessdomain.AgentSession{ID: "s_1", Owner: owner, MachineID: "m_2", Agent: "codex", ExternalID: "abc", Cwd: "/w", Repo: "r",
		KeyHash: "sk1", CreatedAt: t0, LastUsedAt: t0}
	must(t, a.CreateAgentSession(ctx, as))
	rows, err := a.ListMachines(ctx, owner)
	must(t, err)
	if len(rows) != 1 || rows[0].ID != "m_2" || rows[0].Sessions != 1 {
		t.Fatalf("ListMachines must skip removed machines and count sessions: %+v", rows)
	}
	testAgentSessions(t, a)
	testPairings(t, a)
	testPendingPairings(t, a)
}

// testMachineChanges stores machine m_1 and removes it: each change writes
// its own column, and none changes a removed machine or brings it back.
func testMachineChanges(t *testing.T, a access.Store) {
	t.Helper()
	m := &accessdomain.Machine{ID: "m_1", Owner: owner, Name: "vm-03", KeyHash: "kh1", CreatedAt: t0, LastSeenAt: t0}
	must(t, a.CreateMachine(ctx, m))
	must(t, a.RenameMachine(ctx, owner, "m_1", "vm-04"))
	must(t, a.SetMachineKey(ctx, owner, "m_1", "kh2"))
	must(t, a.TouchMachine(ctx, "m_1", t0.Add(time.Minute)))
	wantNotFound(t, a.RenameMachine(ctx, "o_other", "m_1", "x"))
	removed := t0.Add(time.Hour)
	must(t, a.RemoveMachine(ctx, owner, "m_1", removed))
	wantNotFound(t, a.RemoveMachine(ctx, owner, "m_1", removed.Add(time.Hour)))
	wantNotFound(t, a.RenameMachine(ctx, owner, "m_1", "vm-05"))
	wantNotFound(t, a.SetMachineKey(ctx, owner, "m_1", "kh3"))
	must(t, a.TouchMachine(ctx, "m_1", t0.Add(2*time.Hour)))
	gm, err := a.GetMachineByKeyHash(ctx, "kh2")
	must(t, err)
	if gm.Name != "vm-04" || gm.RemovedAt == nil || !gm.RemovedAt.Equal(removed) || !gm.LastSeenAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("machine = %+v", gm)
	}
}

// testAgentSessions works on session s_1 of machine m_2 ("alpha"), next to
// the removed machine m_1.
func testAgentSessions(t *testing.T, a access.Store) {
	t.Helper()
	gas, err := a.GetAgentSessionByExternal(ctx, "m_2", "codex", "abc")
	must(t, err)
	if gas.ID != "s_1" || gas.Cwd != "/w" {
		t.Fatalf("session = %+v", gas)
	}
	testSessionChanges(t, a)
	_, err = a.GetAgentSession(ctx, owner, "s_missing")
	wantNotFound(t, err)
	_, _, err = a.GetAgentSessionNamed(ctx, owner, "s_missing")
	wantNotFound(t, err)
	_, _, err = a.GetAgentSessionNamed(ctx, "o_2", "s_1")
	wantNotFound(t, err)
	if named, machine, err := a.GetAgentSessionNamed(ctx, owner, "s_1"); err != nil || named.ID != "s_1" || named.Cwd != "/w" || machine != "alpha" {
		t.Fatalf("session with its machine = %+v %q %v", named, machine, err)
	}
	rows, _ := a.ListMachines(ctx, owner)
	if rows[0].Sessions != 0 {
		t.Fatal("revoked sessions must not count")
	}
	live := &accessdomain.AgentSession{ID: "s_2", Owner: owner, MachineID: "m_2", Agent: "claude-code", ExternalID: "def",
		KeyHash: "sk3", CreatedAt: t0, LastUsedAt: t0.Add(time.Hour)}
	must(t, a.CreateAgentSession(ctx, live))
	gone := &accessdomain.AgentSession{ID: "s_3", Owner: owner, MachineID: "m_1", Agent: "codex", ExternalID: "x",
		KeyHash: "sk4", CreatedAt: t0, LastUsedAt: t0}
	must(t, a.CreateAgentSession(ctx, gone)) // on the removed machine
	sess, err := a.ListAgentSessions(ctx, owner, 100)
	must(t, err)
	if len(sess) != 1 || sess[0].ID != "s_2" || sess[0].MachineName != "alpha" {
		t.Fatalf("ListAgentSessions must skip revoked sessions and removed machines: %+v", sess)
	}
}

// testPairings pairs a new machine as "alpha" (m_2).
func testPairings(t *testing.T, a access.Store) {
	t.Helper()
	p := &accessdomain.Pairing{ID: "pr_1", Code: "KQ7-4XM", SecretHash: "sh", Hostname: "box", Status: accessdomain.PairingPending,
		CreatedAt: t0, ExpiresAt: t0.Add(10 * time.Minute)}
	must(t, a.CreatePairing(ctx, p))
	gp, err := a.GetPendingPairingByCode(ctx, "KQ7-4XM")
	must(t, err)
	gp.Status, gp.Owner, gp.MachineID, gp.MachineName = accessdomain.PairingApproved, owner, "m_2", "alpha"
	must(t, a.UpdatePairing(ctx, gp, accessdomain.PairingPending))
	if err := a.UpdatePairing(ctx, gp, accessdomain.PairingPending); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a pairing approved twice: %v", err)
	}
	_, err = a.GetPendingPairingByCode(ctx, "KQ7-4XM")
	wantNotFound(t, err)
	gp, err = a.GetPairing(ctx, "pr_1")
	must(t, err)
	if gp.Status != accessdomain.PairingApproved || gp.MachineName != "alpha" {
		t.Fatalf("pairing = %+v", gp)
	}
}

// testPendingPairings lists only pending, private-origin, unexpired pairings,
// oldest first, at most 50.
func testPendingPairings(t *testing.T, a access.Store) {
	t.Helper()
	now := t0.Add(time.Hour)
	live := &accessdomain.Pairing{ID: "pr_live", Code: "AAA-BBB", SecretHash: "sh", Hostname: "box-live",
		Status: accessdomain.PairingPending, PrivateOrigin: true, CreatedAt: t0, ExpiresAt: now.Add(time.Minute)}
	expired := &accessdomain.Pairing{ID: "pr_old", Code: "AAA-CCC", SecretHash: "sh", Hostname: "box-old",
		Status: accessdomain.PairingPending, PrivateOrigin: true, CreatedAt: t0.Add(2 * time.Second), ExpiresAt: now}
	approved := &accessdomain.Pairing{ID: "pr_done", Code: "AAA-DDD", SecretHash: "sh", Hostname: "box-done",
		Status: accessdomain.PairingPending, PrivateOrigin: true, CreatedAt: t0.Add(time.Second), ExpiresAt: now.Add(time.Minute)}
	remote := &accessdomain.Pairing{ID: "pr_public", Code: "AAA-EEE", SecretHash: "sh", Hostname: "box-public",
		Status: accessdomain.PairingPending, PrivateOrigin: false, CreatedAt: t0.Add(3 * time.Second), ExpiresAt: now.Add(time.Minute)}
	for _, p := range []*accessdomain.Pairing{live, expired, approved, remote} {
		must(t, a.CreatePairing(ctx, p))
	}
	approved.Status = accessdomain.PairingApproved
	must(t, a.UpdatePairing(ctx, approved, accessdomain.PairingPending))
	rows, err := a.ListPendingPairings(ctx, now)
	must(t, err)
	if len(rows) != 1 || rows[0].ID != "pr_live" || rows[0].Code != "AAA-BBB" || rows[0].Hostname != "box-live" ||
		!rows[0].ExpiresAt.Equal(now.Add(time.Minute)) || !rows[0].PrivateOrigin {
		t.Fatalf("pending pairings = %+v", rows)
	}
	if rows, err := a.ListPendingPairings(ctx, now.Add(time.Minute)); err != nil || len(rows) != 0 {
		t.Fatalf("expired pending pairings = %+v, %v", rows, err)
	}
	for i := range 55 {
		p := &accessdomain.Pairing{ID: fmt.Sprintf("pr_more_%02d", i), Code: "BBB-BBB", SecretHash: "sh", Hostname: "box",
			Status: accessdomain.PairingPending, PrivateOrigin: true, CreatedAt: now.Add(time.Duration(i+1) * time.Second),
			ExpiresAt: now.Add(time.Hour)}
		must(t, a.CreatePairing(ctx, p))
	}
	rows, err = a.ListPendingPairings(ctx, now)
	must(t, err)
	if len(rows) != 50 || rows[0].ID != "pr_live" {
		t.Fatalf("pending pairings limit = %d rows, first %q", len(rows), rows[0].ID)
	}
}

// testSessionChanges rekeys and revokes session s_1: a rekey keeps the cwd
// and repo it isn't given, and nothing changes a revoked session or brings
// it back.
func testSessionChanges(t *testing.T, a access.Store) {
	t.Helper()
	ok, err := a.RekeyAgentSession(ctx, access.Rekey{SessionID: "s_1", KeyHash: "sk2", Repo: "r2", At: t0.Add(time.Minute)})
	must(t, err)
	gas, _, _ := a.GetAgentSessionByKeyHash(ctx, "sk2")
	if !ok || gas == nil || gas.Cwd != "/w" || gas.Repo != "r2" || !gas.LastUsedAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("rekeyed: %v %+v", ok, gas)
	}
	revoked := t0.Add(2 * time.Minute)
	if ok, err := a.RevokeAgentSession(ctx, owner, "s_1", revoked); err != nil || !ok {
		t.Fatalf("revoke: %v %v", ok, err)
	}
	if ok, err := a.RevokeAgentSession(ctx, owner, "s_1", revoked.Add(time.Hour)); err != nil || ok {
		t.Fatalf("revoked twice: %v %v", ok, err)
	}
	if ok, err := a.RekeyAgentSession(ctx, access.Rekey{SessionID: "s_1", KeyHash: "sk9", At: revoked}); err != nil || ok {
		t.Fatalf("rekeyed after the revoke: %v %v", ok, err)
	}
	must(t, a.TouchAgentSession(ctx, "s_1", t0.Add(time.Hour)))
	gas, _, err = a.GetAgentSessionByKeyHash(ctx, "sk2")
	must(t, err)
	if gas.RevokedAt == nil || !gas.RevokedAt.Equal(revoked) || !gas.LastUsedAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("a revoked session changed: %+v", gas)
	}
}

func testMachineGrants(t *testing.T, s Store) {
	machine, session := seed(t, s)
	_, other := seed(t, s)
	direct := newGrant(t, "t_direct", permissiondomain.ScopeMachine, machine)
	via := newGrant(t, "t_via", permissiondomain.ScopeSession, session)
	kept := newGrant(t, "t_other", permissiondomain.ScopeSession, other)
	foreign := newGrant(t, "t_via", permissiondomain.ScopeSession, session)
	foreign.Owner = "o_2"
	for _, g := range []*permissiondomain.Grant{direct, via, kept, foreign} {
		must(t, s.Permission().CreateGrant(ctx, g))
	}
	got := map[string]string{}
	must(t, s.Access().InTx(ctx, func(r access.Repo) error {
		ended, err := r.EndMachineAccess(ctx, owner, machine, t0)
		for _, e := range ended {
			got[e.RefID] = e.ArtifactID
		}
		return err
	}))
	if !maps.Equal(got, map[string]string{direct.ID: direct.ArtifactID, via.ID: via.ArtifactID}) {
		t.Errorf("ended grants: %v", got)
	}
	for _, g := range []*permissiondomain.Grant{kept, foreign} {
		left, err := s.Permission().ListGrants(ctx, g.Owner, "")
		must(t, err)
		if len(left) != 1 || left[0].ID != g.ID {
			t.Errorf("remaining grants for %s: %v", g.Owner, left)
		}
	}
}
