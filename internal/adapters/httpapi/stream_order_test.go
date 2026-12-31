package httpapi_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

var ctx = context.Background()

// memLog is an event log whose commits the test controls: a number is handed
// out by numbered and becomes readable only on commit.
type memLog struct {
	mu        sync.Mutex
	committed []eventlogdomain.Event
}

// numbered appends with a number the test chose.
type numbered int64

func (n numbered) AppendEvent(_ context.Context, e *eventlogdomain.Event) error {
	e.Seq = int64(n)
	return nil
}

func (n numbered) AppendEventForAll(ctx context.Context, e, _ eventlogdomain.Event) ([]eventlogdomain.Event, error) {
	err := n.AppendEvent(ctx, &e)
	return []eventlogdomain.Event{e}, err
}

func (l *memLog) commit(e eventlogdomain.Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.committed = append(l.committed, e)
	slices.SortFunc(l.committed, func(a, b eventlogdomain.Event) int { return int(a.Seq - b.Seq) })
}

func (l *memLog) ListEvents(_ context.Context, owner kernel.OwnerID, after int64, limit int) ([]eventlogdomain.Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []eventlogdomain.Event
	for _, e := range l.committed {
		if e.Owner == owner && e.Seq > after && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}

func (l *memLog) ListEventsAfter(_ context.Context, after int64, limit int) ([]eventlogdomain.Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []eventlogdomain.Event
	for _, e := range l.committed {
		if e.Seq > after && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}

func (l *memLog) OldestSeq(context.Context, kernel.OwnerID) (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.committed[0].Seq, nil
}

func (l *memLog) LatestSeq(ctx context.Context, _ kernel.OwnerID) (int64, error) {
	return l.MaxSeq(ctx)
}

func (l *memLog) MaxSeq(context.Context) (int64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.committed[len(l.committed)-1].Seq, nil
}

func (l *memLog) DeleteEventsBefore(context.Context, time.Time) (int64, error) { return 0, nil }

// sseClient collects the change ids of one stream connection.
type sseClient struct {
	ids    chan int64
	ready  chan struct{}
	cancel context.CancelFunc
}

func openStream(t *testing.T, url, token string, lastID int64) *sseClient {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", url+"/api/v1/events/stream", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if lastID > 0 {
		req.Header.Set("Last-Event-ID", strconv.FormatInt(lastID, 10))
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	c := &sseClient{ids: make(chan int64, 1<<14), ready: make(chan struct{}), cancel: cancel}
	go c.read(res.Body)
	return c
}

func (c *sseClient) read(body io.ReadCloser) {
	defer body.Close()
	defer close(c.ids)
	var id int64
	for sc := bufio.NewScanner(body); sc.Scan(); {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "id: "); ok {
			id, _ = strconv.ParseInt(v, 10, 64)
		}
		switch line {
		case "event: ready": // its number is where the stream starts, not a change
			close(c.ready)
		case "event: change":
			c.ids <- id
		}
	}
}

// next returns the next change id, or an error after a generous timeout. It
// does not fail the test itself, so goroutines can call it.
func (c *sseClient) next() (int64, error) {
	select {
	case id, ok := <-c.ids:
		if !ok {
			return 0, errors.New("stream closed")
		}
		return id, nil
	case <-time.After(5 * time.Second):
		return 0, errors.New("no change arrived")
	}
}

func (c *sseClient) want(t *testing.T, ids ...int64) {
	t.Helper()
	for _, want := range ids {
		got, err := c.next()
		if err != nil || got != want {
			t.Fatalf("got change %d (%v), want %d", got, err, want)
		}
	}
}

func waitSubscribers(b *eventlog.Bus, n int) {
	for b.Len() < n {
		runtime.Gosched()
	}
}

// The transaction numbered 3 commits and reaches the bus before the one
// numbered 2: neither a live stream nor a resume may skip 2.
func TestStreamKeepsSequenceOrderWhenCommitsAreOutOfOrder(t *testing.T) {
	e := testkit.New(t)
	owner, tok := e.Owner(t)
	ev := func(seq int64) eventlogdomain.Event {
		return eventlogdomain.Event{Seq: seq, Owner: owner, Kind: spec.EventPostAdded}
	}
	log := &memLog{}
	log.commit(ev(1))
	bus := eventlog.NewBus(1)
	srv := httptest.NewServer(httpapi.New(httpapi.Deps{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts, Library: e.Library, Sharing: e.Sharing, Legal: e.Legal, Files: e.Files, Catalog: e.Catalog,
		Notify: e.Notify, FileShare: e.FileShare, Events: log, Bus: bus, Clock: kernel.SystemClock{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}))
	t.Cleanup(srv.Close) // after the clients disconnect (cleanups run last first)
	live := openStream(t, srv.URL, tok, 0)
	<-live.ready

	slow, fast := bus.Batch(), bus.Batch()
	if _, err := slow.Append(ctx, numbered(2), ev(2)); err != nil {
		t.Fatal(err)
	}
	if _, err := fast.Append(ctx, numbered(3), ev(3)); err != nil {
		t.Fatal(err)
	}
	log.commit(ev(3))
	fast.Commit()

	resumed := openStream(t, srv.URL, tok, 1)
	waitSubscribers(bus, 2)
	h := &harness{srv: srv}
	var list spec.EventList
	h.mustCall(t, "GET", "/api/v1/events?after=1", tok, nil, &list)
	if len(list.Events) != 0 || list.Last != 1 {
		t.Fatalf("poll returned %+v while 2 may still commit", list)
	}

	log.commit(ev(2))
	slow.Commit()
	live.want(t, 2, 3)
	resumed.want(t, 2, 3)
	h.mustCall(t, "GET", "/api/v1/events?after=1", tok, nil, &list)
	if len(list.Events) != 2 || list.Last != 3 {
		t.Fatalf("poll after commit %+v", list)
	}

	next := bus.Batch()
	if _, err := next.Append(ctx, numbered(4), ev(4)); err != nil {
		t.Fatal(err)
	}
	log.commit(ev(4))
	next.Commit()
	live.want(t, 4) // nothing repeated in between
	resumed.want(t, 4)
}

// Many writers, live streams and clients that drop and resume with
// Last-Event-ID: every change reaches every client once, in order.
func TestStreamStressExactlyOnceInOrder(t *testing.T) {
	const writers, writes, resumers = 8, 25, 4
	h := newHarness(t)
	owner, tok := h.Owner(t)
	machines := pairMachines(t, h, owner, writers)
	start := h.Bus.Released()
	clients := []*sseClient{openStream(t, h.srv.URL, tok, 0), openStream(t, h.srv.URL, tok, 0)}
	for _, c := range clients {
		<-c.ready
	}

	var wg sync.WaitGroup
	for w, id := range machines {
		wg.Go(func() {
			for i := range writes {
				if err := h.Access.RenameMachine(ctx, &accessdomain.Principal{Owner: owner}, id, "vm-"+strconv.Itoa(w)+"-"+strconv.Itoa(i)); err != nil {
					t.Error(err)
				}
			}
		})
	}
	got := make([][]int64, resumers)
	for r := range resumers {
		wg.Go(func() {
			var err error
			if got[r], err = resumeRepeatedly(t, h.srv.URL, tok, start, start+writers*writes, 3+r); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	want := storedSeqs(t, h, owner, start)
	if len(want) != writers*writes {
		t.Fatalf("%d changes stored, want %d", len(want), writers*writes)
	}
	for _, c := range clients {
		got = append(got, take(t, c, len(want)))
	}
	for i, seen := range got {
		if !slices.Equal(seen, want) {
			t.Fatalf("client %d: got %v, want %v", i, seen, want)
		}
	}
}

func pairMachines(t *testing.T, h *harness, owner kernel.OwnerID, n int) []string {
	t.Helper()
	for i := range n {
		h.Machine(t, "vm-"+strconv.Itoa(i))
	}
	list, err := h.Access.Machines(ctx, &accessdomain.Principal{Owner: owner})
	if err != nil || len(list.Machines) != n {
		t.Fatalf("machines %+v, %v", list, err)
	}
	ids := make([]string, n)
	for i, m := range list.Machines {
		ids[i] = m.ID
	}
	return ids
}

func storedSeqs(t *testing.T, h *harness, owner kernel.OwnerID, after int64) []int64 {
	t.Helper()
	evs, err := h.Store.Events().ListEvents(ctx, owner, after, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	seqs := make([]int64, 0, len(evs))
	for _, e := range evs {
		seqs = append(seqs, e.Seq)
	}
	return seqs
}

// resumeRepeatedly reads `every` changes per connection, then drops it and
// resumes from the last id seen, until it has seen the change numbered last
// (with one owner and no rollbacks, numbers run without gaps).
func resumeRepeatedly(t *testing.T, url, token string, from, last int64, every int) ([]int64, error) {
	var seen []int64
	cursor := from
	for cursor < last {
		c := openStream(t, url, token, cursor)
		for range every {
			id, err := c.next()
			if err != nil {
				return seen, err
			}
			seen = append(seen, id)
			if cursor = id; cursor >= last {
				break
			}
		}
		c.cancel()
	}
	return seen, nil
}

func take(t *testing.T, c *sseClient, n int) []int64 {
	t.Helper()
	out := make([]int64, 0, n)
	for range n {
		id, err := c.next()
		if err != nil {
			t.Fatalf("after %d changes: %v", len(out), err)
		}
		out = append(out, id)
	}
	return out
}
