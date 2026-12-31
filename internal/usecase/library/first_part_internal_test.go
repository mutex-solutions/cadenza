package library

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// A list that stops at its limit says so, and one that just fits doesn't.
func TestAListThatStopsAtItsLimitSaysSo(t *testing.T) {
	a := Actor{Owner: "o_1", MachineID: "m_1", SessionID: "s_1", Agent: "claude"}
	lists := map[string]struct {
		limit int
		read  func(*Service) (int, string, error)
	}{
		"list": {maxListed, func(s *Service) (int, string, error) {
			out, err := s.Artifacts(context.Background(), a)
			return len(out.Artifacts), out.Next, err
		}},
		"artifacts": {maxAgentThreads, func(s *Service) (int, string, error) {
			out, err := s.AgentThreads(context.Background(), a)
			return len(out.Threads), out.Next, err
		}},
	}
	for name, l := range lists {
		for _, more := range []int{0, 1} {
			repo := &limitedRepo{}
			for i := range l.limit + more {
				repo.rows = append(repo.rows, ThreadRow{Thread: Thread{ID: fmt.Sprintf("t_%d", i), Owner: "o_1", Author: permissiondomain.AuthorAgent, MachineID: "m_1", SessionID: "s_1"}})
			}
			perms := &countingPerms{policy: permissiondomain.NewPolicy(a.viewer(), permissiondomain.PolicyData{Level: permissiondomain.LevelSameMachine, For: rowIDs(repo.rows)})}
			n, next, err := l.read(&Service{store: storeOf{Repo: repo}, perms: perms})
			if err != nil || n != l.limit || strings.Contains(next, "first part") != (more > 0) {
				t.Errorf("%s with %d more: %d shown, says %q, %v", name, more, n, next, err)
			}
			if more > 0 && !strings.Contains(next, fmt.Sprint(l.limit)) {
				t.Errorf("%s doesn't say how many it shows: %q", name, next)
			}
		}
	}
}

// limitedRepo reads no more than it is asked for, as storage does.
type limitedRepo struct{ machineRepo }

func (r *limitedRepo) AgentList(ctx context.Context, v permissiondomain.Viewer, limit int) ([]ThreadRow, error) {
	rows, err := r.machineRepo.AgentList(ctx, v, limit)
	return rows[:min(limit, len(rows))], err
}

func (r *limitedRepo) Continuable(ctx context.Context, v permissiondomain.Viewer, limit int) ([]ThreadRow, error) {
	return r.AgentList(ctx, v, limit)
}

func TestEditGrantsDoNotCountTowardsTheSessionsLimit(t *testing.T) {
	a := Actor{Owner: "o_1", MachineID: "m_1", SessionID: "s_1", Agent: "claude"}
	for _, tc := range []struct{ extra, other bool }{{false, false}, {false, true}, {true, true}} {
		repo := &machineRepo{}
		data := permissiondomain.PolicyData{Level: permissiondomain.LevelSameMachine}
		add := func(id, session string, edit bool) {
			th := Thread{ID: id, Owner: a.Owner, Author: permissiondomain.AuthorAgent, MachineID: a.MachineID, SessionID: session}
			repo.rows = append(repo.rows, ThreadRow{Thread: th})
			if session != a.SessionID {
				data.Grants = append(data.Grants, permissiondomain.Grant{Owner: a.Owner, ArtifactID: id, Scope: permissiondomain.ScopeSession, SubjectID: a.SessionID, CanEdit: edit})
			}
		}
		add("t_new", "s_old", true)
		if tc.other {
			add("t_read", "s_old", false)
		}
		want := []string{"t_new"}
		for i := range maxAgentThreads {
			id := fmt.Sprintf("t_%d", i)
			add(id, a.SessionID, false)
			want = append(want, id)
		}
		if tc.extra {
			add("t_extra", a.SessionID, false)
		}
		if tc.other {
			add("t_old", "s_old", true)
			want = append(want, "t_old")
		}
		perms := &countingPerms{policy: permissiondomain.NewPolicy(a.viewer(), data)}
		out, err := (&Service{store: storeOf{Repo: repo}, perms: perms}).AgentThreads(t.Context(), a)
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Threads) != len(want) || (out.Next != "") != tc.extra {
			t.Errorf("%+v: got %d rows, want %d, next %q", tc, len(out.Threads), len(want), out.Next)
			continue
		}
		for i, row := range out.Threads {
			if row.ID != want[i] {
				t.Fatalf("row %d: got %s, want %s", i, row.ID, want[i])
			}
		}
	}
}
