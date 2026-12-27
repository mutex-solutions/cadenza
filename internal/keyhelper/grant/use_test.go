package grant_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/grant"
)

func mustStart(t *testing.T, u keyhelper.Use) func(int) {
	t.Helper()
	done, err := u.Start(t.Context(), t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return done
}

func wantTotal(t *testing.T, u keyhelper.Use, uses, last int) {
	t.Helper()
	if n, l := u.Total(); n != uses || l != last {
		t.Errorf("%d uses, last %d, want %d, %d", n, l, uses, last)
	}
}

func TestAFifthRequestWaitsForAPlace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := grant.NewUse()
		done := make([]func(int), 4)
		for i := range done {
			done[i] = mustStart(t, u)
		}
		var fifth atomic.Bool
		go func() {
			d, err := u.Start(t.Context(), t.Context())
			if err != nil {
				t.Error(err)
				return
			}
			fifth.Store(true)
			d(204)
		}()
		synctest.Wait()
		if fifth.Load() {
			t.Error("five at once")
		}
		wantTotal(t, u, 4, 0)
		done[0](200)
		done[0](200) // a second time frees no second place
		synctest.Wait()
		if !fifth.Load() {
			t.Error("the fifth never ran")
		}
		wantTotal(t, u, 5, 204)
		mustStart(t, u)
		soon, cancel := context.WithCancel(t.Context())
		time.AfterFunc(time.Second, cancel)
		if _, err := u.Start(soon, t.Context()); err == nil {
			t.Error("done twice made room for two")
		}
	})
}

func TestFiveHundredRequestsAndNoMore(t *testing.T) {
	u := grant.NewUse()
	for range 498 {
		mustStart(t, u)(200)
	}
	var passed, refused atomic.Int32
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() {
			switch done, err := u.Start(t.Context(), t.Context()); {
			case err == nil:
				passed.Add(1)
				done(200)
			case errors.Is(err, keyhelper.ErrLimit):
				refused.Add(1)
			}
		})
	}
	all.Wait()
	if passed.Load() != 2 || refused.Load() != 2 {
		t.Errorf("of four, %d passed and %d were over the limit, want 2 and 2", passed.Load(), refused.Load())
	}
	wantTotal(t, u, 500, 200)
}

// Whichever of the two is over, the request doesn't run, isn't counted and
// takes no place: neither at once nor after it waited.
func TestARequestWhoseLeaveIsOverIsNotCounted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, which := range []string{"the connection", "the leave"} {
			u := grant.NewUse()
			start := func(over context.Context) error {
				var err error
				if which == "the leave" {
					_, err = u.Start(t.Context(), over)
				} else {
					_, err = u.Start(over, t.Context())
				}
				return err
			}
			gone, cancel := context.WithCancel(t.Context())
			cancel()
			for range 100 { // with places free
				if start(gone) == nil {
					t.Fatalf("%s is over and the request runs", which)
				}
			}
			wantTotal(t, u, 0, 0)
			var done [4]func(int)
			for i := range done {
				done[i] = mustStart(t, u)
			}
			soon, cancel := context.WithCancel(t.Context())
			out := make(chan error, 1)
			go func() { out <- start(soon) }()
			synctest.Wait()
			cancel()
			synctest.Wait()
			select {
			case err := <-out:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("%s: %v", which, err)
				}
			default:
				t.Errorf("%s is over and the request still waits", which)
				done[0](200)
				if err := <-out; err == nil {
					t.Error("and it ran")
				}
			}
			wantTotal(t, u, 4, 0)
		}
	})
}

// Only the newest request says how the last one ended, whatever ends first.
func TestTheNewestRequestSaysHowTheLastOneEnded(t *testing.T) {
	u := grant.NewUse()
	first, second := mustStart(t, u), mustStart(t, u)
	second(200)
	first(500)
	wantTotal(t, u, 2, 200)
	third := mustStart(t, u)
	wantTotal(t, u, 3, 0)
	third(0) // no whole reply
	wantTotal(t, u, 3, 0)
	for _, odd := range []int{-1, 1000} { // the server would refuse the whole report
		mustStart(t, u)(odd)
		if _, last := u.Total(); last != 0 {
			t.Errorf("status %d is kept", odd)
		}
	}
	mustStart(t, u)(999)
	wantTotal(t, u, 6, 999)
}

func TestSixteenConnectionsWithoutAPass(t *testing.T) {
	u := grant.NewUse()
	leave := make([]func(), 16)
	for i := range leave {
		var ok bool
		if leave[i], ok = u.Enter(); !ok {
			t.Fatalf("connection %d has no place", i+1)
		}
	}
	if _, ok := u.Enter(); ok {
		t.Error("a seventeenth got in")
	}
	leave[0]()
	leave[0]()
	if _, ok := u.Enter(); !ok {
		t.Error("a place that was left stays taken")
	}
	if _, ok := u.Enter(); ok {
		t.Error("leaving twice made room for two")
	}
	wantTotal(t, u, 0, 0)
}
