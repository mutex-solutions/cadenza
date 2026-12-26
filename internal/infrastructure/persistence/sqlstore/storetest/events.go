package storetest

import (
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testMaxSeq checks the number the bus is seeded with at start: the highest
// in the log, of any owner.
func testMaxSeq(t *testing.T, s Store) {
	if n, err := s.Events().MaxSeq(ctx); err != nil || n != 0 {
		t.Fatalf("empty log: MaxSeq = %d, %v", n, err)
	}
	var last int64
	for _, o := range []kernel.OwnerID{owner, "o_other"} {
		e := &eventlogdomain.Event{Owner: o, Kind: eventlogdomain.EventPostAdded, At: t0}
		must(t, s.Library().AppendEvent(ctx, e))
		last = e.Seq
	}
	if n, err := s.Events().MaxSeq(ctx); err != nil || n != last {
		t.Fatalf("MaxSeq = %d, %v; want %d", n, err, last)
	}
}

// testEventOrder runs concurrent transactions that append through one bus,
// some rolling back, while clients follow live or resume from storage up to
// their subscription's From. Each must see every committed event once, in
// order. On Postgres the commits really do land out of order.
func testEventOrder(t *testing.T, s Store) {
	const writers, txs, resumers = 8, 30, 4
	bus := eventlog.NewBus(0)
	clients := []*follower{follow(t, s, bus, 0), follow(t, s, bus, 0)}
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			for i := range txs {
				write(t, s, bus, (w+i)%5 == 0)
			}
		})
	}
	var mu sync.Mutex
	for range resumers {
		wg.Go(func() {
			f := follow(t, s, bus, bus.Released())
			mu.Lock()
			clients = append(clients, f)
			mu.Unlock()
		})
	}
	wg.Wait()
	for _, f := range clients {
		f.got = append(f.got, drain(f.sub)...)
		want := seqsAfter(t, s, f.cursor)
		if !slices.Equal(f.got, want) {
			t.Fatalf("client from %d saw %v, want %v", f.cursor, f.got, want)
		}
	}
	if total := seqsAfter(t, s, 0); len(total) != writers*txs*4/5*2 {
		t.Fatalf("%d events committed, want %d", len(total), writers*txs*4/5*2)
	}
}

// write appends two events in one transaction and commits it, or rolls back.
func write(t *testing.T, s Store, bus *eventlog.Bus, rollBack bool) {
	batch := bus.Batch()
	defer batch.Abort()
	err := s.Library().InTx(ctx, func(tx library.Repo) error {
		for range 2 {
			if _, err := batch.Append(ctx, tx, eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventPostAdded, At: t0}); err != nil {
				return err
			}
			runtime.Gosched()
		}
		if rollBack {
			return kernel.Conflict("roll back")
		}
		return nil
	})
	if err == nil {
		batch.Commit()
	} else if !rollBack {
		t.Error(err)
	}
}

// follower is a client that read storage after cursor up to its
// subscription's From and then takes live events.
type follower struct {
	cursor int64
	sub    *eventlog.Subscription
	got    []int64
}

func follow(t *testing.T, s Store, bus *eventlog.Bus, cursor int64) *follower {
	f := &follower{cursor: cursor, sub: bus.Subscribe(1 << 12)}
	t.Cleanup(f.sub.Close)
	for _, seq := range seqsAfter(t, s, cursor) {
		if seq <= f.sub.From {
			f.got = append(f.got, seq)
		}
	}
	return f
}

func seqsAfter(t *testing.T, s Store, after int64) []int64 {
	evs, err := s.Events().ListEvents(ctx, owner, after, 1<<20)
	if err != nil {
		t.Error(err)
	}
	out := make([]int64, 0, len(evs))
	for _, e := range evs {
		out = append(out, e.Seq)
	}
	return out
}

// drain returns what is buffered on sub; with no batch open, every committed
// event has been delivered.
func drain(sub *eventlog.Subscription) []int64 {
	var out []int64
	for {
		select {
		case e := <-sub.C:
			out = append(out, e.Seq)
		default:
			return out
		}
	}
}
func testTransactions(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	err := r.InTx(ctx, func(tx library.Repo) error {
		if err := tx.CreateThread(ctx, th); err != nil {
			return err
		}
		e := &eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventThreadCreated, ThreadID: th.ID, At: t0}
		if err := tx.AppendEvent(ctx, e); err != nil {
			return err
		}
		return kernel.Conflict("roll back")
	})
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("InTx must return fn's error, got %v", err)
	}
	_, err = r.GetThread(ctx, owner, th.ID)
	wantNotFound(t, err)
	if latest, _ := s.Events().LatestSeq(ctx, owner); latest != 0 {
		t.Fatal("rolled-back event was kept")
	}
	must(t, s.Access().InTx(ctx, func(tx access.Repo) error {
		return tx.CreateOwner(ctx, &accessdomain.Owner{ID: owner, PasswordHash: "h", CreatedAt: t0})
	}))
	if _, err := s.Access().GetOwner(ctx); err != nil {
		t.Fatal("committed owner missing")
	}
}

func testEvents(t *testing.T, s Store) {
	r := s.Library()
	ev := s.Events()
	if n, _ := ev.OldestSeq(ctx, owner); n != 0 {
		t.Fatal("empty log oldest must be 0")
	}
	var seqs []int64
	for i := range 5 {
		e := &eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventPostAdded, ThreadID: "t_1", RefID: "p", SessionID: "s", At: t0.Add(time.Duration(i) * time.Hour)}
		must(t, r.AppendEvent(ctx, e))
		seqs = append(seqs, e.Seq)
	}
	other := &eventlogdomain.Event{Owner: "o_other", Kind: eventlogdomain.EventPostAdded, At: t0}
	must(t, r.AppendEvent(ctx, other))
	for i := 1; i < len(seqs); i++ {
		if seqs[i] <= seqs[i-1] {
			t.Fatalf("seqs not increasing: %v", seqs)
		}
	}
	got, err := ev.ListEvents(ctx, owner, seqs[1], 2)
	must(t, err)
	if len(got) != 2 || got[0].Seq != seqs[2] || got[0].ThreadID != "t_1" || got[0].SessionID != "s" || !got[0].At.Equal(t0.Add(2*time.Hour)) {
		t.Fatalf("ListEvents: %+v", got)
	}
	checkEventsAfter(t, ev, seqs)
	latest, _ := ev.LatestSeq(ctx, owner)
	oldest, _ := ev.OldestSeq(ctx, owner)
	if latest != seqs[4] || oldest != seqs[0] {
		t.Fatalf("latest %d oldest %d", latest, oldest)
	}
	n, err := ev.DeleteEventsBefore(ctx, t0.Add(2*time.Hour))
	must(t, err)
	if n != 3 { // two of owner's, one of the other owner's
		t.Fatalf("pruned %d", n)
	}
	if oldest, _ = ev.OldestSeq(ctx, owner); oldest != seqs[2] {
		t.Fatalf("oldest after prune %d", oldest)
	}
	checkExpiredEvents(t, s, other, seqs[4])
}

func checkExpiredEvents(t *testing.T, s Store, other *eventlogdomain.Event, latest int64) {
	t.Helper()
	ev := s.Events()
	if oldest, err := ev.OldestSeq(ctx, other.Owner); err != nil || oldest != other.Seq+1 {
		t.Fatalf("empty replay boundary = %d, %v; want %d", oldest, err, other.Seq+1)
	}
	_, err := ev.DeleteEventsBefore(ctx, t0.Add(6*time.Hour))
	must(t, err)
	if last, err := ev.LatestSeq(ctx, owner); err != nil || last != latest {
		t.Fatalf("last pruned = %d, %v; want %d", last, err, latest)
	}
	if last, err := ev.MaxSeq(ctx); err != nil || last != other.Seq {
		t.Fatalf("restart cursor = %d, %v; want %d", last, err, other.Seq)
	}
	if got := seqsAfter(t, s, 0); len(got) != 0 {
		t.Fatalf("replayed expired changes: %v", got)
	}
}

func checkEventsAfter(t *testing.T, ev eventlogdomain.Reader, seqs []int64) {
	t.Helper()
	all, err := ev.ListEventsAfter(ctx, seqs[1], 10)
	must(t, err)
	if len(all) != 4 || all[0].Seq != seqs[2] || all[2].Seq != seqs[4] || all[3].Owner != "o_other" {
		t.Fatalf("ListEventsAfter: %+v", all)
	}
}
