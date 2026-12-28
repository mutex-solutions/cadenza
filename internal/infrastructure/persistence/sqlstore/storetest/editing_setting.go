package storetest

import (
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// What the store keeps of the account's choice "Agents may edit", and what
// the edit check reads of a session.

// storedMayEdit reports whether the stored policy lets the session edit the
// thread, which it did not make. A deleted thread is edited by nobody.
func storedMayEdit(t *testing.T, s Store, threadID, sessionID string) bool {
	t.Helper()
	th, err := s.Library().GetThread(ctx, owner, threadID)
	if kernel.Is(err, kernel.KindNotFound) {
		return false
	}
	must(t, err)
	p, err := s.Library().SessionPolicy(ctx, owner, sessionID, threadID, t0.Add(-time.Hour))
	must(t, err)
	return p.MayEdit(th.Artifact())
}

// choiceOf is what o's agents may edit, read together with the level, which
// must be the level read alone.
func choiceOf(t *testing.T, r permission.Store, o kernel.OwnerID) permissiondomain.AgentsEdit {
	t.Helper()
	l, v, err := r.Choices(ctx, o)
	must(t, err)
	if own, err := r.GetLevel(ctx, o); err != nil || own != l {
		t.Fatalf("the level read with the choice is %v, alone %v (%v)", l, own, err)
	}
	return v
}

// The choice is "own" until the owner changes it, is kept apart from the
// level, and comes with the policy.
func testAgentsEdit(t *testing.T, s Store) {
	r := s.Permission()
	get := func(o kernel.OwnerID) permissiondomain.AgentsEdit {
		t.Helper()
		return choiceOf(t, r, o)
	}
	inPolicy := func(v permissiondomain.Viewer) permissiondomain.PolicyData {
		t.Helper()
		d, err := r.PolicyFor(ctx, v)
		must(t, err)
		return d
	}
	if get(owner) != permissiondomain.AgentsEditOwn || inPolicy(pv1).AgentsEdit != permissiondomain.AgentsEditOwn {
		t.Fatal("an account that never chose: want own")
	}
	must(t, r.SetAgentsEdit(ctx, owner, permissiondomain.AgentsEditEachOther, t0))
	if l, err := r.GetLevel(ctx, owner); err != nil || l != permissiondomain.DefaultLevel {
		t.Fatalf("choosing it changed the level: %v, %v", l, err)
	}
	if d := inPolicy(pv1); get(owner) != permissiondomain.AgentsEditEachOther || d.AgentsEdit != permissiondomain.AgentsEditEachOther ||
		d.Level != permissiondomain.DefaultLevel {
		t.Fatalf("after choosing each other: %q, policy %+v", get(owner), d)
	}
	other := permissiondomain.Viewer{Owner: "o_2", MachineID: pv1.MachineID, SessionID: pv1.SessionID}
	if get("o_2") != permissiondomain.AgentsEditOwn || inPolicy(other).AgentsEdit != permissiondomain.AgentsEditOwn {
		t.Fatal("another account got the choice")
	}
	must(t, r.SetLevel(ctx, owner, permissiondomain.LevelOwnWork, t0))
	if d := inPolicy(pv1); d.AgentsEdit != permissiondomain.AgentsEditEachOther || d.Level != permissiondomain.LevelOwnWork {
		t.Fatalf("changing the level changed the choice: %+v", d)
	}
	must(t, r.SetAgentsEdit(ctx, owner, permissiondomain.AgentsEditOwn, t0))
	if l, _ := r.GetLevel(ctx, owner); get(owner) != permissiondomain.AgentsEditOwn || l != permissiondomain.LevelOwnWork {
		t.Fatalf("back to own: %q, level %v", get(owner), l)
	}
}

// The owner's no to a request to edit comes with that session's policy and
// in the artifact's list, whatever the owner changes about who can read. A no
// to a request to read is none.
func testEditRefusals(t *testing.T, s Store) {
	r := s.Permission()
	deny := func(v permissiondomain.Viewer, artifact string, edit bool) *permission.Request {
		t.Helper()
		x, err := permission.NewRequest(v, artifact, "", edit, t0)
		must(t, err)
		must(t, r.CreateRequest(ctx, x))
		at := t0.Add(time.Minute)
		x.Status, x.DecidedAt = permissiondomain.RequestDenied, &at
		must(t, r.UpdateRequest(ctx, x))
		return x
	}
	deny(pv1, "t_1", true)
	deny(pv1, "t_2", false)
	deny(pv2, "t_2", true)
	waiting, err := permission.NewRequest(pv2, "t_1", "", true, t0)
	must(t, err)
	must(t, r.CreateRequest(ctx, waiting))
	refused := func(what string, v permissiondomain.Viewer, artifacts []string, want ...permissiondomain.Refusal) {
		t.Helper()
		d, err := r.PolicyFor(ctx, v, artifacts...)
		must(t, err)
		if !slices.Equal(d.Refused, want) {
			t.Fatalf("%s: the policy has the refusals %+v, want %+v", what, d.Refused, want)
		}
	}
	listed := func(what string, o kernel.OwnerID, artifact string, want ...permissiondomain.Refusal) {
		t.Helper()
		got, err := r.EditRefusals(ctx, o, artifact)
		must(t, err)
		if !slices.Equal(got, want) {
			t.Fatalf("%s: the list has %+v, want %+v", what, got, want)
		}
	}
	no1 := permissiondomain.Refusal{ArtifactID: "t_1", SessionID: pv1.SessionID}
	no2 := permissiondomain.Refusal{ArtifactID: "t_2", SessionID: pv2.SessionID}
	refused("every artifact", pv1, []string{"t_1", "t_2"}, no1)
	refused("the artifact", pv1, []string{"t_1"}, no1)
	refused("a no to reading is none to editing", pv1, []string{"t_2"})
	refused("a waiting request, or another session's no", pv2, []string{"t_1"})
	refused("another account", permissiondomain.Viewer{Owner: "o_2", MachineID: pv1.MachineID, SessionID: pv1.SessionID}, []string{"t_1", "t_2"})
	listed("the artifact", owner, "t_1", no1)
	listed("the other artifact", owner, "t_2", no2)
	listed("another account", "o_2", "t_1")
	// A change of the level lets the sessions told no ask to read again; a
	// no to editing stays.
	must(t, r.ForgetDenials(ctx, owner, ""))
	if _, err := r.DeniedRequest(ctx, owner, pv1.SessionID, "t_2", false); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the no to reading after a change of the level: %v", err)
	}
	refused("after a change of the level", pv1, []string{"t_1"}, no1)
	listed("after a change of the level", owner, "t_2", no2)
	// Nor does a change of the artifact's access end it, but the session may
	// ask to read again.
	answers := func(what string, edit, want bool) {
		t.Helper()
		if _, err := r.DeniedRequest(ctx, owner, pv2.SessionID, "t_2", edit); (err == nil) != want {
			t.Fatalf("%s: the no answers it: %v, want %v", what, err, want)
		}
	}
	deny(pv2, "t_3", true)
	must(t, r.ForgetDenials(ctx, owner, "t_2"))
	refused("after a change of the artifact's access", pv2, []string{"t_2"}, no2)
	listed("after a change of the artifact's access", owner, "t_2", no2)
	answers("asking to edit again", true, true)
	answers("asking to read again", false, false)
	if _, err := r.DeniedRequest(ctx, owner, pv2.SessionID, "t_3", false); err != nil {
		t.Fatalf("a no for another artifact stopped answering: %v", err)
	}
}

// Live sessions are not revoked, their machine is not removed, and they were
// used since the moment asked for; the latest used comes first.
func testLiveSessions(t *testing.T, s Store) {
	r, a := s.Permission(), s.Access()
	m1, s1 := seed(t, s)
	_, s2 := seedOn(t, s, m1)
	m3, s3 := seed(t, s)
	m4, s4 := seed(t, s)
	_, s5 := seedOn(t, s, m1)
	must(t, a.TouchAgentSession(ctx, s1, t0.Add(3*time.Hour)))
	must(t, a.TouchAgentSession(ctx, s3, t0.Add(2*time.Hour)))
	must(t, a.TouchAgentSession(ctx, s4, t0.Add(4*time.Hour)))
	must(t, a.TouchAgentSession(ctx, s5, t0.Add(5*time.Hour)))
	if ok, err := a.RevokeAgentSession(ctx, owner, s5, t0.Add(6*time.Hour)); err != nil || !ok {
		t.Fatalf("revoke: %v %v", ok, err)
	}
	must(t, a.RemoveMachine(ctx, owner, m4, t0.Add(6*time.Hour)))
	live := func(what string, o kernel.OwnerID, since time.Time, want ...string) {
		t.Helper()
		vs, err := r.LiveSessions(ctx, o, since)
		must(t, err)
		out := make([]string, 0, len(vs))
		for _, v := range vs {
			if v.Owner != o || v.MachineID == "" || v.Agent == "" || v.Machine == "" || v.LastUsedAt.Before(since) {
				t.Fatalf("a session without its account, machine or names: %+v", v)
			}
			out = append(out, v.SessionID)
		}
		if !slices.Equal(out, want) {
			t.Fatalf("%s: %v, want %v", what, out, want)
		}
	}
	live("live sessions", owner, t0, s1, s3, s2)
	vs, err := r.LiveSessions(ctx, owner, t0)
	must(t, err)
	if vs[1].MachineID != m3 || vs[0].MachineID != m1 {
		t.Fatalf("their machines: %+v", vs)
	}
	live("used in the last hours", owner, t0.Add(time.Hour), s1, s3)
	live("another account", "o_2", t0)
}

// The edit check reads a session's policy with its own machine; a revoked
// session, one not used after the moment asked for, one on a removed machine
// and one of another account have none.
func testSessionPolicy(t *testing.T, s Store) {
	w := newEditWork(t, s, "Plan")
	_, near := seedOn(t, s, w.a.MachineID)
	must(t, s.Permission().SetAgentsEdit(ctx, owner, permissiondomain.AgentsEditEachOther, t0))
	if !storedMayEdit(t, s, w.thread, near) {
		t.Fatal("a session on the maker's machine reads at the default level, so the choice lets it edit")
	}
	if storedMayEdit(t, s, w.thread, w.ed.SessionID) {
		t.Fatal("a session on another machine can't read it, so it can't edit it")
	}
	w.allow(t, s)
	if !storedMayEdit(t, s, w.thread, w.ed.SessionID) {
		t.Fatal("a grant to edit")
	}
	has := func(what string, o kernel.OwnerID, sessionID string, since time.Time, want bool) {
		t.Helper()
		p, err := s.Library().SessionPolicy(ctx, o, sessionID, w.thread, since)
		must(t, err)
		if (p != nil) != want {
			t.Fatalf("%s has a policy: %v, want %v", what, p != nil, want)
		}
		if live, err := s.Library().SessionLiveSince(ctx, o, sessionID, since); err != nil || live != want {
			t.Fatalf("%s is live: %v %v, want %v", what, live, err, want)
		}
	}
	before := t0.Add(-time.Hour)
	has("a session of another account", "o_2", near, before, false)
	// The fixture's sessions were last used at t0.
	has("a session not used since", owner, near, t0, false)
	has("a session used just after", owner, near, t0.Add(-time.Millisecond), true)
	if ok, err := s.Access().RevokeAgentSession(ctx, owner, near, t0.Add(time.Hour)); err != nil || !ok {
		t.Fatalf("revoke: %v %v", ok, err)
	}
	has("a revoked session", owner, near, before, false)
	must(t, s.Access().RemoveMachine(ctx, owner, w.ed.MachineID, t0.Add(time.Hour)))
	if storedMayEdit(t, s, w.thread, w.ed.SessionID) {
		t.Fatal("a session on a removed machine still edits")
	}
	has("no such session", owner, "s_none", before, false)
}
