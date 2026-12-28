package library

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// Storage leaves out what an agent may not see, and the policy decides each
// row it returns all the same: one hidden meanwhile is not listed.
func TestAListedRowIsDecidedAgain(t *testing.T) {
	a := Actor{Owner: "o_1", MachineID: "m_1", SessionID: "s_1"}
	repo := &machineRepo{}
	for i := range 5 {
		th := Thread{ID: fmt.Sprintf("t_%d", i), Owner: "o_1", Author: permissiondomain.AuthorAgent, MachineID: "m_1", SessionID: "s_9"}
		repo.rows = append(repo.rows, ThreadRow{Thread: th})
	}
	perms := &countingPerms{policy: permissiondomain.NewPolicy(a.viewer(), permissiondomain.PolicyData{
		Level: permissiondomain.LevelSameMachine, For: []string{"t_0", "t_1", "t_2", "t_3"},
		Settings: []permissiondomain.Setting{{ArtifactID: "t_1", Hidden: true}}})}
	s := &Service{store: storeOf{Repo: repo}, perms: perms}
	out, err := s.Artifacts(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range out.Artifacts {
		ids = append(ids, e.ID)
	}
	if got := strings.Join(ids, " "); got != "t_0 t_2 t_3" || repo.reads != 1 || perms.loads != 1 {
		t.Fatalf("listed %s in %d reads and %d policies: not t_1, hidden, nor t_4, which the policy knows nothing of", got, repo.reads, perms.loads)
	}
}

// storeOf makes a Store of a Repo for tests that need no transactions and
// read no library pages.
type storeOf struct {
	Repo
	Pages
}

func (s storeOf) InTx(_ context.Context, fn func(Repo) error) error { return fn(s.Repo) }

// machineRepo serves what an agent may see from a fixed list and counts the reads.
type machineRepo struct {
	Repo
	rows  []ThreadRow
	reads int
}

func (r *machineRepo) AgentList(context.Context, permissiondomain.Viewer, int) ([]ThreadRow, error) {
	r.reads++
	return append([]ThreadRow(nil), r.rows...), nil
}

func (r *machineRepo) Continuable(ctx context.Context, v permissiondomain.Viewer, limit int) ([]ThreadRow, error) {
	return r.AgentList(ctx, v, limit)
}

// countingPerms is a Permissions that hands out one policy and counts loads.
type countingPerms struct {
	Permissions
	policy *permissiondomain.Policy
	loads  int
}

func (c *countingPerms) Policy(context.Context, permissiondomain.Viewer, ...string) (*permissiondomain.Policy, error) {
	c.loads++
	return c.policy, nil
}

// An agent's thread list takes one read for its own work, and one policy for
// all it was let edit; what it may not edit any more is left out.
func TestAgentThreadsReadsDontGrow(t *testing.T) {
	a := Actor{Owner: "o_1", MachineID: "m_1", SessionID: "s_1", Agent: "claude"}
	for _, c := range []struct{ mine, others, loads int }{{2, 0, 0}, {60, 0, 0}, {2, 1, 1}, {60, 40, 1}} {
		repo := &machineRepo{}
		data := permissiondomain.PolicyData{Level: permissiondomain.LevelSameMachine}
		for i := range c.mine + c.others {
			th := Thread{ID: fmt.Sprintf("t_%d", i), Owner: "o_1", Author: permissiondomain.AuthorAgent, MachineID: "m_1", SessionID: "s_1"}
			if i >= c.mine {
				th.SessionID = "s_old"
				data.Grants = append(data.Grants, permissiondomain.Grant{Owner: "o_1", ArtifactID: th.ID, Scope: permissiondomain.ScopeSession, SubjectID: "s_1", CanEdit: i > c.mine})
			}
			repo.rows = append(repo.rows, ThreadRow{Thread: th})
		}
		perms := &countingPerms{policy: permissiondomain.NewPolicy(a.viewer(), data)}
		out, err := (&Service{store: storeOf{Repo: repo}, perms: perms}).AgentThreads(context.Background(), a)
		if err != nil {
			t.Fatal(err)
		}
		want := c.mine + max(c.others-1, 0) // the first of the others only to read
		if len(out.Threads) != want || repo.reads != 1 || perms.loads != c.loads {
			t.Fatalf("%+v: %d threads in %d reads and %d policies, want %d threads", c, len(out.Threads), repo.reads, perms.loads, want)
		}
	}
}
