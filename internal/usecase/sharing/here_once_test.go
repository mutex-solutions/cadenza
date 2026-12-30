package sharing_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// besideHosts runs during once, after the owner's sources were read.
type besideHosts struct {
	sharing.Store
	during func()
}

func (b *besideHosts) ListShareHosts(c context.Context, owner kernel.OwnerID) ([]sharingdomain.Host, error) {
	hosts, err := b.Store.ListShareHosts(c, owner)
	if during := b.during; during != nil {
		b.during = nil
		during()
	}
	return hosts, err
}

// Two calls at once add this server as a source once, with one key.
func TestPublishHereAddsThisServerOnce(t *testing.T) {
	f := setup(t)
	var first sharing.ShareHost
	store := &besideHosts{Store: f.Store.Sharing(), during: func() {
		var err error
		first, err = f.Sharing.PublishHere(ctx, f.ana)
		must(t, err)
	}}
	beside := sharing.NewService(sharing.Deps{Store: store, Artifacts: f.Library, Accounts: f.Accounts, Clock: f.Clock, Publisher: f.Bus,
		BaseURL: f.BaseURL, AllowLoopback: true})
	second, err := beside.PublishHere(ctx, f.ana)
	must(t, err)
	hosts, err := f.Store.Sharing().ListShareHosts(ctx, f.ana)
	must(t, err)
	keys, err := f.Store.Sharing().ListHostKeys(ctx, f.ana)
	must(t, err)
	if len(hosts) != 1 || len(keys) != 1 || first.ID != second.ID || !second.Here || !second.Publishes {
		t.Errorf("%d sources and %d keys; the answers are %+v and %+v", len(hosts), len(keys), first, second)
	}
}

func TestFirstAgentListingsAgree(t *testing.T) {
	f := setup(t)
	store := &besideHosts{Store: f.Store.Sharing(), during: func() {
		list, err := f.Sharing.AgentHosts(ctx, f.ana)
		must(t, err)
		if len(list.Hosts) != 1 {
			t.Fatalf("second listing: %+v", list.Hosts)
		}
	}}
	list, err := testService(f, store, nil).AgentHosts(ctx, f.ana)
	must(t, err)
	if len(list.Hosts) != 1 || list.Hosts[0].URL != f.BaseURL {
		t.Fatalf("first listing: %+v, want this server", list.Hosts)
	}
}

func TestFirstAgentListingHonorsRemoval(t *testing.T) {
	f := setup(t)
	// Another device adds and removes this server just before the listing
	// takes the owner lock to add it.
	store := &beforeTx{Store: f.Store.Sharing(), hook: func() {
		must(t, f.Sharing.RemoveHost(ctx, f.ana, f.needsHere(t).ID))
	}}
	list, err := testService(f, store, nil).AgentHosts(ctx, f.ana)
	must(t, err)
	if store.hook != nil || len(list.Hosts) != 0 || f.ownHost(t) != nil {
		t.Fatal("listing restored a removed source")
	}
}

type removalStore struct {
	sharing.Store
	owner kernel.OwnerID
}
type removalRepo struct {
	sharing.Repo
	store *removalStore
}

func (s *removalStore) InTx(c context.Context, fn func(sharing.Repo) error) error {
	return s.Store.InTx(c, func(r sharing.Repo) error { return fn(&removalRepo{r, s}) })
}
func (r *removalRepo) LockOwner(c context.Context, owner kernel.OwnerID) error {
	r.store.owner = owner
	return r.Repo.LockOwner(c, owner)
}
func TestRemovalLocksTheOwner(t *testing.T) {
	f := setup(t)
	store := &removalStore{Store: f.Store.Sharing()}
	must(t, testService(f, store, nil).RemoveHost(ctx, f.ana, f.needsHere(t).ID))
	if store.owner != f.ana {
		t.Fatal("removed without locking the owner")
	}
}

func BenchmarkFirstAgentListing(b *testing.B) {
	e := testkit.New(b)
	e.Public(b)
	for i := 0; b.Loop(); i++ {
		b.StopTimer()
		owner, _ := e.Person(b, fmt.Sprintf("member%d", i))
		b.StartTimer()
		list, err := e.Sharing.AgentHosts(ctx, owner)
		if err != nil || len(list.Hosts) != 1 {
			b.Fatalf("first listing: %+v, %v", list.Hosts, err)
		}
	}
}
