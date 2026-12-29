// The reader count must agree with checking each live session individually.

package storetest

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func testReaderCounts(t *testing.T, s Store) {
	r := s.Access()
	m, first := seed(t, s)
	_, second := seedOn(t, s, m)
	other := &accessdomain.Machine{ID: "m_other", Owner: owner, Name: "laptop", KeyHash: kernel.NewID("k"), CreatedAt: t0, LastSeenAt: t0}
	must(t, r.CreateMachine(ctx, other))
	_, third := seedOn(t, s, other.ID)
	_, old := seedOn(t, s, other.ID)
	since := t0.Add(time.Hour)
	for _, id := range []string{first, second, third} {
		must(t, r.TouchAgentSession(ctx, id, since))
	}
	rng := rand.New(rand.NewPCG(23, 12)) //nolint:gosec // repeatable test cases
	machines := []string{m, other.ID, "m_missing"}
	sessions := []string{first, second, third, old, "s_missing"}
	for i := range 150 {
		switch i {
		case 50:
			_, err := r.RevokeAgentSession(ctx, owner, second, since)
			must(t, err)
		case 100:
			must(t, r.RemoveMachine(ctx, owner, other.ID, since))
		}
		level := permissiondomain.Level(1 + rng.IntN(4))
		a := permissiondomain.Artifact{Owner: owner, ID: "t", Author: permissiondomain.AuthorAgent, MachineID: m, SessionID: first}
		if rng.IntN(2) == 0 {
			a.Author = permissiondomain.AuthorOwner
		}
		rule, err := permissiondomain.NewRule([]string{"follow", "owner", "agents", "machine"}[rng.IntN(4)], machines[rng.IntN(len(machines))])
		must(t, err)
		setting := permissiondomain.Setting{ArtifactID: a.ID, Rule: rule, Hidden: rng.IntN(2) == 0}
		grants := readerGrants(rng, machines, sessions)
		rows, err := r.ListAgentSessions(ctx, owner, 100)
		must(t, err)
		want := 0
		for _, row := range rows {
			v := permissiondomain.Viewer{Owner: row.Owner, MachineID: row.MachineID, SessionID: row.ID}
			p := permissiondomain.NewPolicy(v, permissiondomain.PolicyData{Level: level, Settings: []permissiondomain.Setting{setting}, Grants: grants})
			if !row.LastUsedAt.Before(since) && p.Decide(a) == permissiondomain.Read {
				want++
			}
		}
		readers := permissiondomain.Readers(a, level, setting, grants)
		got, err := r.CountActiveSessions(ctx, owner, since, readers)
		must(t, err)
		if got != want {
			t.Fatalf("case %d: %+v got %d, policy allows %d", i, readers, got, want)
		}
	}
}

func readerGrants(rng *rand.Rand, machines, sessions []string) []permissiondomain.Grant {
	var grants []permissiondomain.Grant
	for range rng.IntN(6) {
		g := permissiondomain.Grant{Owner: owner, ArtifactID: "t", Scope: permissiondomain.ScopeMachine, SubjectID: machines[rng.IntN(len(machines))]}
		if rng.IntN(2) == 0 {
			g.Scope, g.SubjectID = permissiondomain.ScopeSession, sessions[rng.IntN(len(sessions))]
		}
		switch rng.IntN(6) {
		case 0:
			g.Owner = "o_other"
		case 1:
			g.ArtifactID = "t_other"
		}
		grants = append(grants, g)
	}
	return grants
}
