package postgres

import (
	"context"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// meeting opens once two have come.
type meeting struct {
	mu   sync.Mutex
	n    int
	both chan struct{}
}

func newMeeting() *meeting { return &meeting{both: make(chan struct{})} }

func (m *meeting) come() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.n++; m.n == 2 {
		close(m.both)
	}
}

// hereTogether lets two calls read the owner's sources before either adds
// one. A transaction that read them goes on once the other has started: that
// one waits for the account, or has read the same.
type hereTogether struct {
	sharing.Store
	read, started *meeting
}

func (s *hereTogether) ListShareHosts(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Host, error) {
	hosts, err := s.Store.ListShareHosts(ctx, owner)
	s.read.come()
	<-s.read.both
	return hosts, err
}

func (s *hereTogether) InTx(ctx context.Context, fn func(sharing.Repo) error) error {
	return s.Store.InTx(ctx, func(r sharing.Repo) error { return fn(&hereRepo{Repo: r, s: s}) })
}

type hereRepo struct {
	sharing.Repo
	s    *hereTogether
	once sync.Once
}

func (r *hereRepo) LockOwner(ctx context.Context, owner kernel.OwnerID) error {
	r.once.Do(r.s.started.come)
	return r.Repo.LockOwner(ctx, owner)
}

func (r *hereRepo) ListShareHosts(ctx context.Context, owner kernel.OwnerID) ([]sharingdomain.Host, error) {
	hosts, err := r.Repo.ListShareHosts(ctx, owner)
	r.once.Do(r.s.started.come)
	<-r.s.started.both
	return hosts, err
}

// Two calls at once add this server as a source once, with one key: the
// second waits for the account and finds what the first added.
func TestPublishHereAddsThisServerOnce(t *testing.T) {
	s := zane(t)
	store := &hereTogether{Store: s.Sharing(), read: newMeeting(), started: newMeeting()}
	svc := sharing.NewService(sharing.Deps{Store: store, Clock: kernel.NewFakeClock(handlesAt), Publisher: eventlog.NewBus(0), Accounts: nobodyHere{},
		Files: noFiles{}, BaseURL: "https://team.test"})
	var wg sync.WaitGroup
	var got [2]sharing.ShareHost
	var errs [2]error
	for i := range got {
		wg.Go(func() { got[i], errs[i] = svc.PublishHere(t.Context(), "o_z") })
	}
	wg.Wait()
	must(t, errs[0])
	must(t, errs[1])
	hosts, err := s.Sharing().ListShareHosts(t.Context(), "o_z")
	must(t, err)
	keys, err := s.Sharing().ListHostKeys(t.Context(), "o_z")
	must(t, err)
	if len(hosts) != 1 || len(keys) != 1 || got[0].ID != got[1].ID || !got[0].Here {
		t.Errorf("%d sources and %d keys; the answers are %+v and %+v", len(hosts), len(keys), got[0], got[1])
	}
}
