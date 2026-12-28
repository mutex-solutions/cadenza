// Automatic updates end in time and are shared out between accounts and hosts.
package sharing_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// realTime is the clock of a synctest bubble.
type realTime struct{}

func (realTime) Now() time.Time { return time.Now() }

// oneFile has a newer version of every original, with one file.
type oneFile struct {
	dueArtifacts
	size int64
}

func (a oneFile) Snapshot(context.Context, kernel.OwnerID, string, int) (library.Snapshot, error) {
	return library.Snapshot{Version: 2, Title: "Plan", Files: []media.FileRef{{SHA256: "ab", Name: "a.bin", Size: a.size}}}, nil
}

type signedLinks struct{ sharing.Files }

func (signedLinks) CopyDownloads(_ context.Context, _ kernel.OwnerID, refs []media.FileRef, _ []int) ([]files.FileURL, error) {
	return make([]files.FileURL, len(refs)), nil
}

// tricklingHost takes files without end on hosts named stuck, takes pace for
// each on the others, and notes which copies it got.
type tricklingHost struct {
	sharing.Remote
	pace  time.Duration
	mu    sync.Mutex
	stuck map[string]time.Duration // how long an upload was held, by host
	got   []string
	// holding is how many stuck hosts take a file now.
	holding int
}

func (h *tricklingHost) Upload(ctx context.Context, c sharing.Conn, _ []sharing.FileSource) (bool, error) {
	if !strings.Contains(c.URL, "stuck") {
		time.Sleep(h.pace)
		return true, nil
	}
	start := time.Now()
	h.mu.Lock()
	h.holding++
	h.mu.Unlock()
	select {
	case <-ctx.Done():
	case <-time.After(24 * time.Hour):
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.holding--
	h.stuck[c.URL] = time.Since(start)
	return false, kernel.Unavailable("uploading a file to the source failed")
}

func (h *tricklingHost) Update(_ context.Context, _ sharing.Conn, id string, _ sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.got = append(h.got, id)
	return sharing.IncomingCopyOutput{}, nil
}

func (h *tricklingHost) has(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Contains(h.got, id)
}

func following(id, owner, host string) sharingdomain.Sent {
	return sharingdomain.Sent{ID: "sc_" + id, Owner: kernel.OwnerID(owner), HostID: host, RemoteID: id, ArtifactID: "t_" + id,
		Version: 1, Sync: sharingdomain.SyncAuto, UpdatedAt: time.Unix(1, 0)}
}

func trickling(size int64, rows ...sharingdomain.Sent) (*sharing.Service, *tricklingHost, *mutatingStore) {
	h := &tricklingHost{stuck: map[string]time.Duration{}}
	store := &mutatingStore{rows: rows}
	return sharing.NewService(sharing.Deps{Store: hostCopies{store}, Artifacts: oneFile{size: size}, Files: signedLinks{}, Clock: realTime{},
		Remote: h, Publisher: eventlog.NewBus(0)}), h, store
}

func syncPass(t *testing.T, svc *sharing.Service) time.Duration {
	t.Helper()
	start := time.Now()
	if _, err := svc.SyncDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	return time.Since(start)
}

func TestAutomaticCopyEndsAtItsDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, host, _ := trickling(50<<10*60, following("1", "o1", "stuck"))
		syncPass(t, svc)
		letHostsFinish(10 * time.Minute)
		if got := host.stuck["https://stuck.example"]; got != 3*time.Minute {
			t.Fatalf("an automatic copy of a minute's bytes was held for %s, want 3 minutes", got)
		}
	})
}

func TestCopyUpdatedByHandHasNoDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, host, _ := trickling(1, following("1", "o1", "stuck"))
		if _, err := svc.UpdateCopy(t.Context(), "o1", "sc_1"); err == nil {
			t.Fatal("the copy went through a host that never answers")
		}
		if got := host.stuck["https://stuck.example"]; got != 24*time.Hour {
			t.Fatalf("an update by hand was ended after %s", got)
		}
	})
}

func TestStuckCopyDoesNotHoldUpLaterPasses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, host, store := trickling(50<<10*3600, following("1", "o1", "stuck"))
		if d := syncPass(t, svc); d > sharing.SyncEvery {
			t.Fatalf("the pass took %s", d)
		}
		store.mu.Lock()
		store.rows = append(store.rows, following("2", "o1", "ok"))
		store.mu.Unlock()
		if d := syncPass(t, svc); d > sharing.SyncEvery || !host.has("2") {
			t.Fatalf("after %s the other host's copy arrived: %v", d, host.has("2"))
		}
		letHostsFinish(2 * time.Hour)
	})
}

func TestOneAccountsStuckHostsLeaveRoomForOthers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var rows []sharingdomain.Sent
		for i := range 6 {
			rows = append(rows, following(fmt.Sprint("a", i), "ana", fmt.Sprint("stuck", i)))
		}
		svc, host, store := trickling(50<<10*3600, rows...)
		syncPass(t, svc)
		store.mu.Lock()
		store.rows = append(store.rows, following("b", "bao", "ok"))
		store.mu.Unlock()
		syncPass(t, svc)
		if !host.has("b") {
			t.Fatal("bao's copy waits for ana's hosts")
		}
		letHostsFinish(12 * time.Hour)
	})
}

// A host whose copies take longer than its turn goes on where it stopped, and
// an account that had no turn yet comes before one that did.
func TestTurnsGoOnWhereTheyStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var rows []sharingdomain.Sent
		for _, owner := range []string{"a", "b", "c", "d", "e"} {
			for i := range 4 {
				rows = append(rows, following(fmt.Sprint(owner, i), owner, "slow-"+owner))
			}
		}
		svc, host, _ := trickling(1, rows...)
		host.pace = 20 * time.Second
		syncPass(t, svc)
		letHostsFinish(sharing.SyncEvery)
		if host.has("e0") || len(host.got) != 8 {
			t.Fatalf("after the first pass: %v", host.got)
		}
		syncPass(t, svc)
		letHostsFinish(sharing.SyncEvery)
		if !host.has("e0") || !host.has("a3") {
			t.Fatalf("after the second pass: %v", host.got)
		}
	})
}

// lastHost ends the server while it takes its fourth copy.
type lastHost struct {
	sharing.Remote
	got  atomic.Int32
	stop context.CancelFunc
}

func (*lastHost) Upload(context.Context, sharing.Conn, []sharing.FileSource) (bool, error) {
	return true, nil
}

func (h *lastHost) Update(context.Context, sharing.Conn, string, sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	if h.got.Add(1) == 4 {
		h.stop()
	}
	return sharing.IncomingCopyOutput{}, nil
}

func TestTurnsEndWithTheServer(t *testing.T) {
	var rows []sharingdomain.Sent
	for i := range 40 {
		rows = append(rows, following(fmt.Sprint(i), fmt.Sprint("o", i), fmt.Sprint("h", i)))
	}
	for range 200 {
		synctest.Test(t, func(t *testing.T) { // fails when a turn is left waiting
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			svc := sharing.NewService(sharing.Deps{Store: hostCopies{&mutatingStore{rows: slices.Clone(rows)}}, Artifacts: dueArtifacts{},
				Clock: realTime{}, Remote: &lastHost{stop: cancel}, Publisher: eventlog.NewBus(0)})
			_, _ = svc.SyncDue(ctx)
			svc.RunSync(ctx)
		})
	}
}

// failingHost refuses every copy after most of a turn has passed.
type failingHost struct {
	sharing.Remote
	files []string
}

func (h *failingHost) Upload(context.Context, sharing.Conn, []sharing.FileSource) (bool, error) {
	time.Sleep(sharing.SyncEvery)
	return true, nil
}

func (h *failingHost) Update(_ context.Context, _ sharing.Conn, id string, _ sharing.IncomingCopy) (sharing.IncomingCopyOutput, error) {
	h.files = append(h.files, id)
	return sharing.IncomingCopyOutput{}, kernel.Conflict("not this one")
}

func TestFailingCopyDoesNotKeepItsHostsOthersWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		host := &failingHost{}
		svc := sharing.NewService(sharing.Deps{Store: hostCopies{&mutatingStore{rows: []sharingdomain.Sent{
			following("1", "o1", "h"), following("2", "o1", "h"),
		}}}, Artifacts: dueArtifacts{}, Clock: realTime{}, Remote: host, Publisher: eventlog.NewBus(0)})
		for range 3 {
			syncPass(t, svc)
			letHostsFinish(2 * time.Minute)
		}
		if want := []string{"1", "2", "1"}; !slices.Equal(host.files, want) {
			t.Fatalf("tried %v, want %v", host.files, want)
		}
	})
}

// refusingHost refuses every copy at once, and ends the server when it is
// offered more copies than there are.
type refusingHost struct {
	sharing.Remote
	tried atomic.Int32
	most  int32
	stop  context.CancelFunc
}

func (h *refusingHost) Upload(context.Context, sharing.Conn, []sharing.FileSource) (bool, error) {
	if h.tried.Add(1) > h.most {
		h.stop()
	}
	return false, kernel.Conflict("not this one")
}

// A turn looks at each copy once, also when they fill its last batch exactly.
func TestTurnTriesEachCopyOfAFullBatchOnce(t *testing.T) {
	const batch = 500
	var rows []sharingdomain.Sent
	for i := range batch {
		rows = append(rows, following(fmt.Sprintf("%03d", i), "o1", "h"))
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	host := &refusingHost{most: batch, stop: cancel}
	svc := sharing.NewService(sharing.Deps{Store: hostCopies{&mutatingStore{rows: rows}}, Artifacts: dueArtifacts{}, Clock: realTime{},
		Remote: host, Publisher: eventlog.NewBus(0)})
	_, _ = svc.SyncDue(ctx)
	cancel()
	svc.RunSync(ctx) // waits for the turn
	if got := host.tried.Load(); got != batch {
		t.Fatalf("one turn tried %d copies of %d", got, batch)
	}
}

// heldHost keeps a copy until it is let go, whatever happens to the server.
type heldHost struct {
	sharing.Remote
	taking, letGo chan struct{}
}

func (h *heldHost) Upload(context.Context, sharing.Conn, []sharing.FileSource) (bool, error) {
	close(h.taking)
	<-h.letGo
	return false, kernel.Unavailable("the server is ending")
}

// The store is closed once the worker has ended, so it ends after its copies.
func TestSyncWorkerEndsAfterItsLastCopy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		host := &heldHost{taking: make(chan struct{}), letGo: make(chan struct{})}
		svc := sharing.NewService(sharing.Deps{Store: hostCopies{&mutatingStore{rows: []sharingdomain.Sent{following("1", "o1", "h")}}},
			Artifacts: dueArtifacts{}, Clock: realTime{}, Remote: host, Publisher: eventlog.NewBus(0)})
		go func() { _, _ = svc.SyncDue(ctx) }()
		<-host.taking
		cancel()
		var ended atomic.Bool
		go func() {
			svc.RunSync(ctx)
			ended.Store(true)
		}()
		synctest.Wait()
		if ended.Load() {
			t.Fatal("the worker ended while a copy was under way")
		}
		close(host.letGo)
		synctest.Wait()
		if !ended.Load() {
			t.Fatal("the worker did not end after its last copy")
		}
	})
}

// holds is how many hosts named stuck take a file right now.
func (h *tricklingHost) holds() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.holding
}

// Hosts that kept their turn for hours get two of the slots after that, so new
// lanes find one free whatever number of accounts the slow ones belong to.
func TestLanesThatOutlastTheirTurnGetTwoSlots(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var rows []sharingdomain.Sent
		for i := range 4 {
			rows = append(rows, following(fmt.Sprint("a", i), fmt.Sprint("slow", i), fmt.Sprint("stuck", i)))
		}
		svc, host, store := trickling(50<<10*3600, rows...)
		syncPass(t, svc)
		if got := host.holds(); got != 4 {
			t.Fatalf("%d hosts are under way at first, want 4", got)
		}
		time.Sleep(2 * time.Hour) // the first ones reach their deadline
		for range 3 {
			syncPass(t, svc)
			if got := host.holds(); got != 2 {
				t.Fatalf("%d slow hosts are under way, want 2", got)
			}
		}
		store.mu.Lock()
		store.rows = append(store.rows, following("b", "bao", "ok"))
		store.mu.Unlock()
		syncPass(t, svc)
		if !host.has("b") {
			t.Fatal("bao's copy waits for the slow hosts")
		}
		letHostsFinish(24 * time.Hour)
	})
}
