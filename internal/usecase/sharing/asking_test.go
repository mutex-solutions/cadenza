package sharing_test

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// slowSource answers what it can do when the test says so.
type slowSource struct {
	sharing.PageRemote
	countingRemote
	open   atomic.Int32
	answer chan struct{}
}

func (r *slowSource) Can(ctx context.Context, _ sharing.Conn) (sharing.ShareHostCan, error) {
	r.open.Add(1)
	defer r.open.Add(-1)
	select {
	case <-r.answer:
		return sharing.ShareHostCan{Tell: true}, nil
	case <-ctx.Done():
		return sharing.ShareHostCan{}, ctx.Err()
	}
}

// One account's questions wait for each other once four are open; another
// account's don't wait for them, and one nobody waits for leaves the queue.
func TestAFewQuestionsToSourcesAreOpenAtOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := setupOn(t, testkit.New(t))
		source := &slowSource{answer: make(chan struct{})}
		svc := testService(f, f.Store.Sharing(), source)
		add := func(owner kernel.OwnerID) string {
			h, err := f.Sharing.AddHost(ctx, owner, sharing.ShareHostInput{Name: "Team", URL: linkHost, Key: sharingdomain.PrefixHostKey + string(owner)})
			must(t, err)
			return h.ID
		}
		hosts := map[kernel.OwnerID]string{f.ana: add(f.ana), f.bao: add(f.bao)}
		answered := make(chan error, 16)
		ask := func(c context.Context, owner kernel.OwnerID) {
			go func() {
				_, err := svc.HostCan(c, owner, hosts[owner])
				answered <- err
			}()
		}
		wantOpen := func(what string, want int32) {
			t.Helper()
			synctest.Wait()
			if n := source.open.Load(); n != want {
				t.Errorf("%s: %d questions are open, want %d", what, n, want)
			}
		}
		for range 7 {
			ask(ctx, f.ana)
		}
		wantOpen("seven of one account", 4)
		ask(ctx, f.bao)
		wantOpen("and one of another", 5)
		leaves, cancel := context.WithCancel(ctx)
		ask(leaves, f.ana)
		synctest.Wait()
		cancel()
		if err := <-answered; !kernel.Is(err, kernel.KindUnavailable) {
			t.Errorf("one that left: %v", err)
		}
		close(source.answer)
		for range 8 {
			must(t, <-answered)
		}
		wantOpen("all answered", 0)
	})
}
