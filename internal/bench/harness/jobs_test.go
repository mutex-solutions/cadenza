package harness

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Run one turn directly, without starting timers or waiting for workers.
func probeJobs(t *testing.T, st sharingStore, owner kernel.OwnerID, id string, n int) {
	clock := kernel.NewFakeClock(time.Unix(1700000000, 0))
	f := files.NewService(st.Files(), nil, clock)
	lib := library.NewService(library.Deps{Store: st.Library(), Clock: clock, Files: f})
	share := sharing.NewService(sharing.Deps{Store: st.Sharing(), Clock: clock, Files: f})
	signin := access.NewSignin(access.SigninDeps{Store: st.Access(), Clock: clock})
	push := notify.NewService(notify.Deps{Repo: st.Notify(), Clock: clock, Describe: lib})
	accounts := account.NewService(account.Deps{Store: st.Account(), Clock: clock, Settings: st.Settings()})
	run := func(name string, maxSQL int64, fn func(context.Context) error) {
		t.Helper()
		call := traceCall()
		if err := fn(sqlcount.WithCall(t.Context(), &call.Call)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if repeats := logSQL(t, name, call); repeats != 0 || call.Statements() > maxSQL {
			t.Errorf("%s: %d statements (%d repeated), want at most %d without repeats", name, call.Statements(), repeats, maxSQL)
		}
	}
	run("quiet-hours", 3, push.Tick)
	run("clean-steps", 5, func(ctx context.Context) error { _, err := signin.CleanSteps(ctx); return err })
	agents := access.NewService(st.Access(), clock, nil)
	run("clean-sessions", 1, func(ctx context.Context) error { _, err := agents.CleanSessions(ctx); return err })
	run("prune-events", 2, func(ctx context.Context) error {
		_, err := st.Events().DeleteEventsBefore(ctx, clock.Now().Add(-eventlogdomain.Retention))
		return err
	})
	run("sync", 1, func(ctx context.Context) error { _, err := share.SyncDue(ctx); return err })
	run("keep", 1, func(ctx context.Context) error { _, err := lib.KeepResting(ctx); return err })
	run("sweep-library", 3, func(ctx context.Context) error { _, err := lib.Sweep(ctx); return err })
	run("sweep-copies", 3, func(ctx context.Context) error { _, err := share.Sweep(ctx); return err })
	run("updates-off", 0, func(ctx context.Context) error {
		accounts.RunUpdateCheck(ctx, slog.New(slog.DiscardHandler))
		return nil
	})
	// Arm the daily check once, then measure its next idle turn.
	turn := func(ctx context.Context) error { return updateTurn(ctx, st, clock) }
	if err := turn(t.Context()); err != nil {
		t.Fatal(err)
	}
	run("updates-idle", 5, turn)
	seq, err := st.Events().MaxSeq(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	bus := eventlog.NewBus(seq)
	listeners := make([]*eventlog.Subscription, n)
	for i := range listeners {
		listeners[i] = bus.SubscribeTo(owner, 1)
		defer listeners[i].Close()
	}
	run("fan-out", 1, func(ctx context.Context) error {
		batch := bus.Batch()
		return eventlog.InTx(ctx, batch, st.Library().InTx, func(r library.Repo) error {
			_, err := batch.Append(ctx, r, eventlogdomain.Event{Kind: eventlogdomain.EventArtifactRenamed, Owner: owner, ThreadID: id, At: clock.Now()})
			return err
		})
	})
	for _, sub := range listeners {
		select {
		case e := <-sub.C:
			if e.ThreadID != id {
				t.Fatal("wrong artifact")
			}
		default:
			t.Fatal("missed change")
		}
	}
	run("device-notification", 3, func(ctx context.Context) error {
		return push.Handle(ctx, eventlogdomain.Event{Owner: owner, Seq: bus.Released() + 1, Kind: eventlogdomain.EventDeviceSignedIn, At: clock.Now()})
	})
}

// Stop after the schedule transaction commits, before the next ten-minute tick.
type oneTurn struct {
	account.Store
	stop context.CancelFunc
	err  error
}

func (s *oneTurn) InTx(ctx context.Context, fn func(account.Repo) error) error {
	s.err = s.Store.InTx(ctx, fn)
	s.stop()
	return s.err
}

type offlineUpdates struct{}

func (offlineUpdates) Ask(context.Context, string, string) (string, string) {
	panic("unexpected update request")
}
func (offlineUpdates) Request(string, string) []string { return nil }

func updateTurn(ctx context.Context, st sharingStore, clock kernel.Clock) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	store := &oneTurn{Store: st.Account(), stop: stop}
	svc := account.NewService(account.Deps{Store: store, Settings: st.Settings(), Clock: clock, Updates: offlineUpdates{}, Config: account.Config{UpdateCheck: account.UpdateCheckOn}})
	svc.RunUpdateCheck(ctx, slog.New(slog.DiscardHandler))
	return store.err
}
