package permission

import (
	"context"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// orderSpy notes when a transaction locks the artifact and when it takes
// editing away.
type orderSpy struct {
	*memStore
	did *[]string
}

func (s orderSpy) InTx(ctx context.Context, fn func(Repo) error) error {
	return s.memStore.InTx(ctx, func(Repo) error { return fn(s) })
}

func (s orderSpy) LockArtifact(ctx context.Context, o kernel.OwnerID, id string) (bool, error) {
	*s.did = append(*s.did, "lock "+id)
	return s.memStore.LockArtifact(ctx, o, id)
}

func (s orderSpy) LockRequestArtifact(ctx context.Context, o kernel.OwnerID, id string) (permissiondomain.Artifact, error) {
	*s.did = append(*s.did, "lock "+id)
	return s.memStore.LockRequestArtifact(ctx, o, id)
}

func (s orderSpy) DeleteGrant(ctx context.Context, o kernel.OwnerID, id string) error {
	*s.did = append(*s.did, "take away")
	return s.memStore.DeleteGrant(ctx, o, id)
}

func (s orderSpy) SetGrantEdit(ctx context.Context, o kernel.OwnerID, id string, canEdit bool) error {
	*s.did = append(*s.did, "take away")
	return s.memStore.SetGrantEdit(ctx, o, id, canEdit)
}

// A post holds the artifact's lock while it checks that its session may edit.
// Whatever takes editing away takes that lock first, so the post is in before
// it or refused, never let in by a grant that is already gone.
func TestTakingEditingAwayLocksTheArtifactFirst(t *testing.T) {
	for name, take := range map[string]func(f fixture, request, grant string) error{
		"removing the grant": func(f fixture, _, grant string) error { return f.svc.RemoveGrant(ctx, owner, grant) },
		"turning editing off": func(f fixture, _, grant string) error {
			return f.svc.SetGrantEdit(ctx, owner, grant, GrantEditInput{CanEdit: false})
		},
		"taking the answer back": func(f fixture, request, _ string) error { return f.svc.UndoDecision(ctx, owner, request) },
	} {
		f := editFixture()
		req, err := f.svc.Request(ctx, s3, work, "", true)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.svc.DecideRequest(ctx, owner, req.RequestID, permissiondomain.DecisionAllowEdit); err != nil {
			t.Fatal(err)
		}
		g, err := f.store.GrantFor(ctx, owner, work.ID, permissiondomain.ScopeSession, s3.SessionID)
		if err != nil {
			t.Fatal(err)
		}
		var did []string
		f.svc.store = orderSpy{f.store, &did}
		if err := take(f, req.RequestID, g.ID); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := []string{"lock " + work.ID, "take away"}; !slices.Equal(did, want) {
			t.Errorf("%s: %v, want %v", name, did, want)
		}
	}
}
