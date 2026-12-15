package library

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// pageRepo serves ListThreadsPage from a fixed list, newest first.
type pageRepo struct {
	Repo
	rows  []ThreadRow
	pages int
}

func (r *pageRepo) ListThreadsPage(_ context.Context, _ kernel.OwnerID, offset, limit int) ([]ThreadRow, error) {
	r.pages++
	if offset >= len(r.rows) {
		return nil, nil
	}
	return r.rows[offset:min(offset+limit, len(r.rows))], nil
}

// Hidden artifacts don't take places in an agent's list: it reads on until
// the list is full.
func TestHiddenRowsDontTakeListSlots(t *testing.T) {
	v := permission.Viewer{Owner: "o_1", MachineID: "m_1", SessionID: "s_1"}
	repo := &pageRepo{}
	var hidden []permission.Setting
	for i := range 5 {
		th := Thread{ID: fmt.Sprintf("t_%d", i), Owner: "o_1", Author: permissiondomain.AuthorAgent, MachineID: "m_1", SessionID: "s_9"}
		repo.rows = append(repo.rows, ThreadRow{Thread: th})
		if i < 3 {
			hidden = append(hidden, permission.Setting{ArtifactID: th.ID, Hidden: true})
		}
	}
	s := &Service{store: storeOf{Repo: repo}}
	p := permission.NewPolicy(v, permission.LevelSameMachine, hidden, nil)
	out, err := s.listVisible(context.Background(), Actor{Owner: "o_1", MachineID: "m_1", SessionID: "s_1"}, p, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Artifacts) != 2 || out.Artifacts[0].ID != "t_3" || out.Artifacts[1].ID != "t_4" {
		t.Fatalf("list %+v", out.Artifacts)
	}
	if repo.pages != 3 {
		t.Fatalf("read %d pages, want 3", repo.pages)
	}
}

// storeOf makes a Store of a Repo for tests that need no transactions and
// read no library pages.
type storeOf struct {
	Repo
	Pages
}

func (s storeOf) InTx(_ context.Context, fn func(Repo) error) error { return fn(s.Repo) }

// machineRepo serves ListThreads from a fixed list and counts the reads.
type machineRepo struct {
	Repo
	rows  []ThreadRow
	reads int
}

func (r *machineRepo) ListThreads(context.Context, kernel.OwnerID, string, bool, int) ([]ThreadRow, error) {
	r.reads++
	return append([]ThreadRow(nil), r.rows...), nil
}

// countingPerms is a Permissions that hands out one policy and counts loads.
type countingPerms struct {
	Permissions
	policy *permission.Policy
	loads  int
}

func (c *countingPerms) Policy(context.Context, permission.Viewer, string) (*permission.Policy, error) {
	c.loads++
	return c.policy, nil
}

// agentThreadReads is how many reads AgentThreads makes on a machine with
// mine of the session's own threads and idle of a finished session's.
func agentThreadReads(t *testing.T, mine, idle int) int {
	t.Helper()
	a := Actor{Owner: "o_1", MachineID: "m_1", SessionID: "s_1", Agent: "claude"}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := &machineRepo{}
	for i := range mine + idle {
		th := Thread{ID: fmt.Sprintf("t_%d", i), Owner: "o_1", Author: permissiondomain.AuthorAgent, MachineID: "m_1", SessionID: "s_1"}
		var h Holder
		if i >= mine {
			th.SessionID = "s_old"
			h = Holder{Found: true, Agent: "claude", LastUsed: now.Add(-AdoptAfterIdle)}
		}
		repo.rows = append(repo.rows, ThreadRow{Thread: th, Holder: h})
	}
	perms := &countingPerms{policy: permission.NewPolicy(a.viewer(), permission.LevelSameMachine, nil, nil)}
	s := &Service{store: storeOf{Repo: repo}, perms: perms, clock: kernel.NewFakeClock(now)}
	out, err := s.AgentThreads(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Threads) != mine+idle {
		t.Fatalf("listed %d threads, want %d", len(out.Threads), mine+idle)
	}
	return repo.reads + perms.loads
}

// An agent's thread list costs the same reads however many threads the
// machine has and whoever holds them: a large library must not make it
// load more (the benchmark's growth check).
func TestAgentThreadsReadsDontGrow(t *testing.T) {
	small := agentThreadReads(t, 2, 0)
	for _, c := range []struct{ mine, idle int }{{2, 1}, {60, 40}, {0, 100}} {
		if got := agentThreadReads(t, c.mine, c.idle); got != small {
			t.Fatalf("%d own and %d idle threads take %d reads, a small list %d", c.mine, c.idle, got, small)
		}
	}
}
