package permission

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// fakeSessions are sessions by when they were last used.
type fakeSessions map[permissiondomain.Viewer]time.Time

func (f fakeSessions) CountActiveSessions(_ context.Context, o kernel.OwnerID, since time.Time, readers permissiondomain.ReaderSet) (int, error) {
	n := 0
	for v, used := range f {
		match := readers.All || slices.Contains(readers.Machines, v.MachineID) || slices.Contains(readers.Sessions, v.SessionID)
		if v.Owner == o && !used.Before(since) && match {
			n++
		}
	}
	return n, nil
}

// The count is the policy's answer for each session: the level, the rule,
// Hidden and grants all change it, and it agrees with Policy.
func TestReadersAsksThePolicy(t *testing.T) {
	canvasRule := func(rule, machine string, hidden bool) func(*testing.T, fixture) {
		return func(t *testing.T, f fixture) {
			t.Helper()
			if err := f.svc.SetArtifactAccess(ctx, owner, canvas.ID, ArtifactAccessInput{Rule: rule, MachineID: machine, Hidden: hidden}); err != nil {
				t.Fatal(err)
			}
		}
	}
	level := func(l permissiondomain.Level) func(*testing.T, fixture) {
		return func(t *testing.T, f fixture) {
			t.Helper()
			if _, err := f.svc.SetLevel(ctx, owner, int(l)); err != nil {
				t.Fatal(err)
			}
		}
	}
	grant := func(scope, subject string) func(*testing.T, fixture) {
		return func(t *testing.T, f fixture) {
			t.Helper()
			if _, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: canvas.ID, Scope: scope, SubjectID: subject}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range []struct {
		name string
		do   []func(*testing.T, fixture)
		want int
	}{
		{"your canvas at the default level", nil, 0},
		{"everything", []func(*testing.T, fixture){level(4)}, 3},
		{"everything, but only you", []func(*testing.T, fixture){level(4), canvasRule(permissiondomain.RuleOwnerOnly, "", false)}, 0},
		{"everything, but hidden", []func(*testing.T, fixture){level(4), canvasRule(permissiondomain.RuleFollow, "", true)}, 0},
		{"all agents", []func(*testing.T, fixture){canvasRule(permissiondomain.RuleAllAgents, "", false)}, 3},
		{"one machine", []func(*testing.T, fixture){canvasRule(permissiondomain.RuleMachine, s1.MachineID, false)}, 2},
		{"a grant to a session", []func(*testing.T, fixture){grant(permissiondomain.ScopeSession, s3.SessionID)}, 1},
		{"a grant to a machine and one to a session on it", []func(*testing.T, fixture){
			grant(permissiondomain.ScopeMachine, s1.MachineID), grant(permissiondomain.ScopeSession, s2.SessionID)}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture()
			for _, do := range c.do {
				do(t, f)
			}
			got, err := f.svc.ArtifactAccess(ctx, owner, canvas.ID)
			if err != nil || got.Readers != c.want {
				t.Fatalf("readers %d, want %d (%v)", got.Readers, c.want, err)
			}
			can := 0
			for _, v := range []permissiondomain.Viewer{s1, s2, s3} {
				p, err := f.svc.Policy(ctx, v, canvas.ID)
				if err != nil {
					t.Fatal(err)
				}
				if p.Decide(canvas) == permissiondomain.Read {
					can++
				}
			}
			if can != got.Readers {
				t.Fatalf("%d sessions can read it, the count says %d", can, got.Readers)
			}
		})
	}
}

// A session not used for over 30 days doesn't count.
func TestReadersLeavesOutOldSessions(t *testing.T) {
	f := newFixture()
	if _, err := f.svc.SetLevel(ctx, owner, 4); err != nil {
		t.Fatal(err)
	}
	f.svc.sessions = fakeSessions{s1: t0, s2: t0.Add(-readerWindow), s3: t0.Add(-readerWindow - time.Second),
		{Owner: "o_2", MachineID: "m_x", SessionID: "s_x"}: t0}
	got, err := f.svc.ArtifactAccess(ctx, owner, canvas.ID)
	if err != nil || got.Readers != 2 {
		t.Fatalf("readers %d, want 2 (%v)", got.Readers, err)
	}
	set, err := f.svc.Settings(ctx, owner)
	if err != nil || set.NewReaders != 2 {
		t.Fatalf("a new canvas at this level: %d, want 2 (%v)", set.NewReaders, err)
	}
}

// Unpublished work counts who will read it once it is published again.
func TestReadersOfUnpublishedWork(t *testing.T) {
	f := newFixture()
	if _, err := f.svc.SetLevel(ctx, owner, 4); err != nil {
		t.Fatal(err)
	}
	down := canvas
	down.Unpublished = true
	f.svc.artifacts = fakeArtifacts{canvas.ID: down}
	if got, err := f.svc.ArtifactAccess(ctx, owner, canvas.ID); err != nil || got.Readers != 3 {
		t.Fatalf("readers %d, want 3 (%v)", got.Readers, err)
	}
}

func TestEverythingStillAllowsAgentsWithNoRecentSessions(t *testing.T) {
	f := newFixture()
	f.svc.sessions = fakeSessions{}
	if _, err := f.svc.SetLevel(ctx, owner, 4); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.ArtifactAccess(ctx, owner, canvas.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(got)
	if err != nil || !strings.Contains(string(data), `"all_agents":true`) {
		t.Fatalf("missing all_agents: %s (%v)", data, err)
	}
}
