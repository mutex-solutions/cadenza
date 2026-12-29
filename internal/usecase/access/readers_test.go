// Reader counts must not load the owner's session list.

package access_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

type countingSessions struct {
	access.Store
	lists int
}

func (s *countingSessions) ListAgentSessions(ctx context.Context, owner kernel.OwnerID, limit int) ([]access.SessionRow, error) {
	s.lists++
	return s.Store.ListAgentSessions(ctx, owner, limit)
}

func TestReadersWithoutListingSessions(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	mk := e.Machine(t, "box")
	_, a := e.Session(t, mk, "a")
	_, b := e.Session(t, mk, "b")
	th := library.NewThread(a, "plan", e.Clock.Now())
	if err := e.Store.Library().CreateThread(ctx, th); err != nil {
		t.Fatal(err)
	}
	store := &countingSessions{Store: e.Store.Access()}
	s := permission.NewService(permission.Deps{Store: e.Store.Permission(), Artifacts: library.Artifacts{Store: e.Store.Library()},
		Sessions: access.NewService(store, e.Clock, e.Bus), Clock: e.Clock, Publisher: e.Bus})
	if got, err := s.ArtifactAccess(ctx, owner, th.ID); err != nil || got.Readers != 2 {
		t.Fatalf("same machine: %+v %v", got, err)
	}
	if _, err := s.SetLevel(ctx, owner, permissiondomain.LevelEverything); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.RevokeSession(ctx, owner, b.SessionID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Settings(ctx, owner); err != nil || got.NewReaders != 1 {
		t.Fatalf("after revocation: %+v %v", got, err)
	}
	if store.lists != 0 {
		t.Fatalf("listed all sessions %d times", store.lists)
	}
}
