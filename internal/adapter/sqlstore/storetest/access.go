package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/access"
)

func testAccess(t *testing.T, s Store) {
	a := s.Access()
	_, err := a.GetOwner(ctx)
	wantNotFound(t, err)
	o := &access.Owner{ID: owner, PasswordHash: "h1", CreatedAt: t0}
	must(t, a.SaveOwner(ctx, o))
	o.PasswordHash = "h2"
	must(t, a.SaveOwner(ctx, o))
	got, err := a.GetOwner(ctx)
	must(t, err)
	if got.ID != owner || got.PasswordHash != "h2" || !got.CreatedAt.Equal(t0) {
		t.Fatalf("owner = %+v", got)
	}
	testWebSessions(t, a)

	m := &access.Machine{ID: "m_1", Owner: owner, Name: "vm-03", KeyHash: "kh1", CreatedAt: t0, LastSeenAt: t0}
	must(t, a.CreateMachine(ctx, m))
	removed := t0.Add(time.Hour)
	m.Name, m.KeyHash, m.RemovedAt = "vm-04", "kh2", &removed
	must(t, a.UpdateMachine(ctx, m))
	gm, err := a.GetMachineByKeyHash(ctx, "kh2")
	must(t, err)
	if gm.Name != "vm-04" || gm.RemovedAt == nil || !gm.RemovedAt.Equal(removed) {
		t.Fatalf("machine = %+v", gm)
	}
	_, err = a.GetMachine(ctx, "o_other", "m_1")
	wantNotFound(t, err)
	m2 := &access.Machine{ID: "m_2", Owner: owner, Name: "alpha", KeyHash: "kh3", CreatedAt: t0, LastSeenAt: t0}
	must(t, a.CreateMachine(ctx, m2))
	as := &access.AgentSession{ID: "s_1", Owner: owner, MachineID: "m_2", Agent: "codex", ExternalID: "abc", Cwd: "/w", Repo: "r",
		KeyHash: "sk1", CreatedAt: t0, LastUsedAt: t0}
	must(t, a.CreateAgentSession(ctx, as))
	rows, err := a.ListMachines(ctx, owner)
	must(t, err)
	if len(rows) != 1 || rows[0].ID != "m_2" || rows[0].Sessions != 1 {
		t.Fatalf("ListMachines must skip removed machines and count sessions: %+v", rows)
	}
	testAgentSessions(t, a)
	testPairings(t, a)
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
	revoked := t0.Add(time.Minute)
	gas.KeyHash, gas.RevokedAt, gas.LastUsedAt = "sk2", &revoked, t0.Add(time.Minute)
	must(t, a.UpdateAgentSession(ctx, gas))
	gas, err = a.GetAgentSessionByKeyHash(ctx, "sk2")
	must(t, err)
	if gas.RevokedAt == nil {
		t.Fatal("revoked_at lost")
	}
	_, err = a.GetAgentSession(ctx, owner, "s_missing")
	wantNotFound(t, err)
	rows, _ := a.ListMachines(ctx, owner)
	if rows[0].Sessions != 0 {
		t.Fatal("revoked sessions must not count")
	}
	live := &access.AgentSession{ID: "s_2", Owner: owner, MachineID: "m_2", Agent: "claude-code", ExternalID: "def",
		KeyHash: "sk3", CreatedAt: t0, LastUsedAt: t0.Add(time.Hour)}
	must(t, a.CreateAgentSession(ctx, live))
	gone := &access.AgentSession{ID: "s_3", Owner: owner, MachineID: "m_1", Agent: "codex", ExternalID: "x",
		KeyHash: "sk4", CreatedAt: t0, LastUsedAt: t0}
	must(t, a.CreateAgentSession(ctx, gone)) // on the removed machine
	sess, err := a.ListAgentSessions(ctx, owner)
	must(t, err)
	if len(sess) != 1 || sess[0].ID != "s_2" || sess[0].MachineName != "alpha" {
		t.Fatalf("ListAgentSessions must skip revoked sessions and removed machines: %+v", sess)
	}
}

func testWebSessions(t *testing.T, a access.Store) {
	t.Helper()
	ws := &access.WebSession{TokenHash: "th", Owner: owner, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)}
	must(t, a.CreateWebSession(ctx, ws))
	gws, err := a.GetWebSession(ctx, "th")
	must(t, err)
	if !gws.ExpiresAt.Equal(ws.ExpiresAt) {
		t.Fatal("web session expiry lost")
	}
	must(t, a.DeleteWebSession(ctx, "th"))
	_, err = a.GetWebSession(ctx, "th")
	wantNotFound(t, err)
}

// testPairings pairs a new machine as "alpha" (m_2).
func testPairings(t *testing.T, a access.Store) {
	t.Helper()
	p := &access.Pairing{ID: "pr_1", Code: "KQ7-4XM", SecretHash: "sh", Hostname: "box", Status: access.PairingPending,
		CreatedAt: t0, ExpiresAt: t0.Add(10 * time.Minute)}
	must(t, a.CreatePairing(ctx, p))
	gp, err := a.GetPendingPairingByCode(ctx, "KQ7-4XM")
	must(t, err)
	gp.Status, gp.Owner, gp.MachineID, gp.MachineName = access.PairingApproved, owner, "m_2", "alpha"
	must(t, a.UpdatePairing(ctx, gp))
	_, err = a.GetPendingPairingByCode(ctx, "KQ7-4XM")
	wantNotFound(t, err)
	gp, err = a.GetPairing(ctx, "pr_1")
	must(t, err)
	if gp.Status != access.PairingApproved || gp.MachineName != "alpha" {
		t.Fatalf("pairing = %+v", gp)
	}
}
