// One unavailable host should not delay updates to another.
package sharing_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

type hostCopies struct{ *mutatingStore }

func (hostCopies) GetShareHost(_ context.Context, _ kernel.OwnerID, id string) (*sharingdomain.Host, error) {
	return &sharingdomain.Host{ID: id, URL: "https://" + id + ".example"}, nil
}

type delayedHost struct {
	sharing.Remote
	slow int
	fast time.Time
}

func (h *delayedHost) Upload(_ context.Context, c sharing.Conn, _ []sharing.FileSource) (bool, error) {
	if c.URL == "https://slow.example" {
		h.slow++
		<-time.After(5 * time.Minute)
		return false, kernel.Unavailable("host not answering")
	}
	h.fast = time.Now()
	return true, nil
}

func (*delayedHost) Update(context.Context, sharing.Conn, string, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	return sharing.IncomingCopyOutput{}, nil
}

func TestAutoSyncIsolatesHostsAndBacksOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		clock := kernel.NewFakeClock(start)
		remote := &delayedHost{}
		store := hostCopies{&mutatingStore{rows: []sharingdomain.Sent{
			{ID: "sc_1", Owner: "o1", HostID: "slow", RemoteID: "c_1", ArtifactID: "t_1", Version: 1, Sync: sharingdomain.SyncAuto},
			{ID: "sc_2", Owner: "o1", HostID: "fast", RemoteID: "c_2", ArtifactID: "t_2", Version: 1, Sync: sharingdomain.SyncAuto},
		}}}
		svc := sharing.NewService(sharing.Deps{Store: store, Artifacts: dueArtifacts{}, Clock: clock, Remote: remote, Publisher: eventlog.NewBus(0)})
		if n, err := svc.SyncDue(t.Context()); err != nil || n != 1 {
			t.Fatalf("updated %d: %v", n, err)
		}
		letHostsFinish(5 * time.Minute) // the slow host gives up
		if d := remote.fast.Sub(start); d >= sharing.SyncEvery {
			t.Errorf("second host waited %s", d)
		}
		clock.Advance(sharing.SyncEvery)
		if _, err := svc.SyncDue(t.Context()); err != nil {
			t.Fatal(err)
		}
		if remote.slow != 1 {
			t.Errorf("%d attempts before backoff ended", remote.slow)
		}
		clock.Advance(sharing.SyncEvery)
		_, err := svc.SyncDue(t.Context())
		letHostsFinish(5 * time.Minute)
		if err != nil || remote.slow != 2 {
			t.Fatalf("after backoff: %d attempts, %v", remote.slow, err)
		}
	})
}

// letHostsFinish waits, in a synctest bubble, for copies that outlast their pass.
func letHostsFinish(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

type busyHost struct {
	sharing.Remote
	clock *kernel.FakeClock
	calls int
}

func (h *busyHost) Upload(context.Context, sharing.Conn, []sharing.FileSource) (bool, error) {
	h.calls++
	h.clock.Advance(sharing.SyncEvery)
	return false, kernel.Conflict("try later")
}

func TestAutoSyncYieldsAfterASlowFailure(t *testing.T) {
	clock := kernel.NewFakeClock(time.Unix(1, 0))
	remote := &busyHost{clock: clock}
	store := hostCopies{&mutatingStore{rows: []sharingdomain.Sent{
		{ID: "sc_1", Owner: "o1", HostID: "busy", RemoteID: "c_1", ArtifactID: "t_1", Version: 1, Sync: sharingdomain.SyncAuto},
		{ID: "sc_2", Owner: "o1", HostID: "busy", RemoteID: "c_2", ArtifactID: "t_2", Version: 1, Sync: sharingdomain.SyncAuto},
	}}}
	svc := sharing.NewService(sharing.Deps{Store: store, Artifacts: dueArtifacts{}, Clock: clock, Remote: remote, Publisher: eventlog.NewBus(0)})
	if _, err := svc.SyncDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if remote.calls != 1 {
		t.Fatalf("attempts = %d", remote.calls)
	}
}
