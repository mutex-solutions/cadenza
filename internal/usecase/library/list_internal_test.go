package library

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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
	v := permissiondomain.Viewer{Owner: "o_1", MachineID: "m_1", SessionID: "s_1"}
	repo := &pageRepo{}
	var hidden []permissiondomain.Setting
	for i := range 5 {
		th := Thread{ID: fmt.Sprintf("t_%d", i), Owner: "o_1", Author: permissiondomain.AuthorAgent, MachineID: "m_1", SessionID: "s_9"}
		repo.rows = append(repo.rows, ThreadRow{Thread: th})
		if i < 3 {
			hidden = append(hidden, permissiondomain.Setting{ArtifactID: th.ID, Hidden: true})
		}
	}
	s := &Service{store: storeOf{Repo: repo}}
	p := permissiondomain.NewPolicy(v, permissiondomain.PolicyData{Level: permissiondomain.LevelSameMachine, Settings: hidden})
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
	rows      []ThreadRow
	elsewhere []ThreadRow
	reads     int
}

func (r *machineRepo) ListThreads(context.Context, kernel.OwnerID, string, bool, int) ([]ThreadRow, error) {
	r.reads++
	return append([]ThreadRow(nil), r.rows...), nil
}

// countingPerms is a Permissions that hands out one policy and counts loads.
type countingPerms struct {
	Permissions
	policy *permissiondomain.Policy
	loads  int
}

func (c *countingPerms) Policy(context.Context, permissiondomain.Viewer, string) (*permissiondomain.Policy, error) {
	c.loads++
	return c.policy, nil
}

// agentThreadReads is how many reads AgentThreads makes on a machine with
// mine of the session's own threads and idle of a finished session's, which
// it does not list: they are not its own.
func agentThreadReads(t *testing.T, mine, idle int) int {
	t.Helper()
	a := Actor{Owner: "o_1", MachineID: "m_1", SessionID: "s_1", Agent: "claude"}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := &machineRepo{}
	for i := range mine + idle {
		th := Thread{ID: fmt.Sprintf("t_%d", i), Owner: "o_1", Author: permissiondomain.AuthorAgent, MachineID: "m_1", SessionID: "s_1"}
		if i >= mine {
			th.SessionID = "s_old"
		}
		repo.rows = append(repo.rows, ThreadRow{Thread: th})
	}
	perms := &countingPerms{policy: permissiondomain.NewPolicy(a.viewer(), permissiondomain.PolicyData{Level: permissiondomain.LevelSameMachine})}
	s := &Service{store: storeOf{Repo: repo}, perms: perms, clock: kernel.NewFakeClock(now)}
	out, err := s.AgentThreads(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Threads) != mine {
		t.Fatalf("listed %d threads, want its own %d", len(out.Threads), mine)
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

func (r *machineRepo) GetThreadRow(_ context.Context, _ kernel.OwnerID, id string) (*ThreadRow, error) {
	for _, row := range r.elsewhere {
		if row.ID == id {
			return &row, nil
		}
	}
	return nil, kernel.NotFound("no artifact %s", id)
}

// What a session may edit stands among its own work, newest first, and in the
// same order each time.
func TestAgentThreadsAreNewestFirst(t *testing.T) {
	a := Actor{Owner: "o_1", MachineID: "m_1", SessionID: "s_1", Agent: "claude"}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	made := func(id, session string, ago int) ThreadRow {
		return ThreadRow{Thread: Thread{ID: id, Owner: "o_1", Author: permissiondomain.AuthorAgent, MachineID: "m_1", SessionID: session,
			UpdatedAt: now.Add(-time.Duration(ago) * time.Minute)}}
	}
	repo := &machineRepo{rows: []ThreadRow{made("t_1", "s_1", 1), made("t_4", "s_1", 4)}}
	var grants []permissiondomain.Grant
	for _, row := range []ThreadRow{made("t_5", "s_2", 5), made("t_3", "s_2", 3), made("t_0", "s_2", 0), made("t_2b", "s_2", 2), made("t_2a", "s_2", 2)} {
		repo.elsewhere = append(repo.elsewhere, row)
		grants = append(grants, permissiondomain.Grant{ID: "g_" + row.ID, Owner: "o_1", ArtifactID: row.ID, Scope: permissiondomain.ScopeSession, SubjectID: "s_1", CanEdit: true})
	}
	perms := &countingPerms{policy: permissiondomain.NewPolicy(a.viewer(), permissiondomain.PolicyData{Level: permissiondomain.LevelSameMachine, Grants: grants})}
	s := &Service{store: storeOf{Repo: repo}, perms: perms, clock: kernel.NewFakeClock(now)}
	for range 20 {
		out, err := s.AgentThreads(context.Background(), a)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, th := range out.Threads {
			ids = append(ids, th.ID)
		}
		if got, want := strings.Join(ids, " "), "t_0 t_1 t_2a t_2b t_3 t_4 t_5"; got != want {
			t.Fatalf("listed %s, want %s", got, want)
		}
	}
}
