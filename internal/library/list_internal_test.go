package library

import (
	"context"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/permission"
	"github.com/mutex-solutions/cadenza/internal/spec"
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
		th := Thread{ID: fmt.Sprintf("t_%d", i), Owner: "o_1", Author: spec.AuthorAgent, MachineID: "m_1", SessionID: "s_9"}
		repo.rows = append(repo.rows, ThreadRow{Thread: th})
		if i < 3 {
			hidden = append(hidden, permission.Setting{ArtifactID: th.ID, Hidden: true})
		}
	}
	s := &Service{store: storeOf{repo}}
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

// storeOf makes a Store of a Repo for tests that need no transactions.
type storeOf struct{ Repo }

func (s storeOf) InTx(_ context.Context, fn func(Repo) error) error { return fn(s.Repo) }
