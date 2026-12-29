package sharing_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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
