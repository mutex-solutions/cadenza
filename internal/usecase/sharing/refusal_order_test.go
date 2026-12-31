package sharing_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// SQLite serializes writers even without the owner lock. Check the order
// inside the transaction too, so both engines exercise the same guarantee.
type refusalStore struct {
	sharing.Store
	t *testing.T
}

type refusalRepo struct {
	sharing.Repo
	t      *testing.T
	locked kernel.OwnerID
}

func (s refusalStore) InTx(ctx context.Context, fn func(sharing.Repo) error) error {
	return s.Store.InTx(ctx, func(r sharing.Repo) error { return fn(&refusalRepo{Repo: r, t: s.t}) })
}

func (r *refusalRepo) LockOwner(ctx context.Context, owner kernel.OwnerID) error {
	r.locked = owner
	return r.Repo.LockOwner(ctx, owner)
}

func (r *refusalRepo) HoldArtifact(ctx context.Context, owner kernel.OwnerID, id string) error {
	if r.locked != owner {
		r.t.Error("artifact locked before owner")
	}
	return r.Repo.HoldArtifact(ctx, owner, id)
}

func TestRefusalAndHostReplacement(t *testing.T) {
	for name, in := range placesOnTeam {
		for _, first := range []string{"refusal first", "replacement first"} {
			t.Run(name+"/"+first, func(t *testing.T) {
				f, home, w, h := twoServers(t)
				id := f.asked(t, home, h.ID, in)
				st := &storeBefore{Store: refusalStore{f.Store.Sharing(), t}}
				deciding := testService(f, st, w)
				var next sharing.ShareHost
				deny := func() error {
					_, err := deciding.DecidePublish(ctx, f.ana, id, sharing.PublishAnswer{Decision: sharingdomain.PublishDeny})
					return err
				}
				want := 0
				if first == "replacement first" {
					st.before = func() { next = f.anotherKey(t, home, h.ID) }
					wantKind(t, deny(), kernel.KindConflict, "answer after replacement")
				} else {
					replacing := &storeBefore{Store: f.Store.Sharing(), before: func() { must(t, deny()) }}
					next = f.anotherKey(t, testService(f, replacing, w), h.ID)
					want = 1
				}
				refused, err := st.ListRefusedOnHost(ctx, f.ana, next.ID)
				must(t, err)
				if len(refused) != want {
					t.Fatalf("got %d refusals, want %d", len(refused), want)
				}
				nothingWaits(t, f, home)
			})
		}
	}
}
