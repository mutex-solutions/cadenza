package sharing

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A call through to any of these nil ports fails the test.
type unreachableSource struct {
	Remote
	PageRemote
	LinkRemote
	Connector
	NameReader
	LinkChecker
}

func TestEverySourceMethodStopsAtTheLimit(t *testing.T) {
	raw := unreachableSource{}
	s := NewService(Deps{Remote: raw, Connector: raw, NameReader: raw, LinkChecker: raw, Clock: kernel.NewFakeClock(time.Time{})})
	const owner = "one"
	for range HostAsksPerMinute {
		if err := s.asking.minute.take(owner); err != nil {
			t.Fatal(err)
		}
	}
	for port, target := range map[reflect.Type]any{
		reflect.TypeFor[Remote]():      s.d.Remote,
		reflect.TypeFor[PageRemote]():  s.d.Remote,
		reflect.TypeFor[LinkRemote]():  s.d.Remote,
		reflect.TypeFor[Connector]():   s.d.Connector,
		reflect.TypeFor[NameReader]():  s.d.NameReader,
		reflect.TypeFor[LinkChecker](): s.d.LinkChecker,
	} {
		for i := range port.NumMethod() {
			m := port.Method(i)
			t.Run(m.Name, func(t *testing.T) {
				ctx, end := s.action(t.Context(), owner)
				defer end()
				args := []reflect.Value{reflect.ValueOf(ctx)}
				for j := 1; j < m.Type.NumIn(); j++ {
					args = append(args, reflect.Zero(m.Type.In(j)))
				}
				out := reflect.ValueOf(target).MethodByName(m.Name).Call(args)
				err, _ := out[len(out)-1].Interface().(error)
				if !kernel.Is(err, kernel.KindRateLimited) {
					t.Fatalf("past the limit: %v", err)
				}
				switch m.Name {
				case "Remove", "TakeOut", "SetPage":
					return
				}
				closing, finish := s.closingAction(t.Context(), owner)
				defer finish()
				args[0] = reflect.ValueOf(closing)
				out = reflect.ValueOf(target).MethodByName(m.Name).Call(args)
				err, _ = out[len(out)-1].Interface().(error)
				if !kernel.Is(err, kernel.KindUnavailable) {
					t.Fatalf("during closing: %v", err)
				}
			})
		}
	}
}

// Each link waits until the test has counted all the open calls.
type waitingLinks struct {
	entered chan struct{}
	answer  chan struct{}
}

func (w waitingLinks) CheckLink(context.Context, string, string) (LinkState, error) {
	w.entered <- struct{}{}
	<-w.answer
	return LinkUp, nil
}

func TestAutomaticChecksLeaveAllFourPlacesForPeople(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := waitingLinks{make(chan struct{}, 8), make(chan struct{})}
		s := NewService(Deps{LinkChecker: w, Clock: kernel.NewFakeClock(time.Time{})})
		var all sync.WaitGroup
		ask := func(ctx context.Context, link string) {
			if _, err := s.d.LinkChecker.CheckLink(ctx, link, "copy"); err != nil {
				t.Error(err)
			}
		}
		for _, link := range []string{"https://one.test/p/a", "https://two.test/p/b", "https://three.test/p/c"} {
			all.Go(func() { ask(s.automatic(t.Context(), "owner"), link) })
		}
		synctest.Wait()
		if n := len(w.entered); n != 2 {
			t.Errorf("automatic checks: %d open, want 2", n)
		}
		for range 5 {
			all.Go(func() { ctx, end := s.action(t.Context(), "owner"); defer end(); ask(ctx, "https://one.test/p/d") })
		}
		synctest.Wait()
		if n := len(w.entered); n != 6 {
			t.Errorf("with people: %d open, want 2 + 4", n)
		}
		close(w.answer)
		all.Wait()
	})
}

func HoldOrdinaryPlaces(t *testing.T, s *Service, owner kernel.OwnerID) {
	for i := range HostAsksPerMinute {
		ctx, end := s.action(t.Context(), owner)
		if _, err := s.d.Remote.(PageRemote).Can(ctx, Conn{}); err != nil {
			t.Fatal(err)
		}
		if i < HostAsksPerMinute-4 {
			end()
		} else {
			t.Cleanup(end)
		}
	}
}

type waitingRemoval struct {
	Remote
	entered chan struct{}
	answer  chan struct{}
}

func (w waitingRemoval) Remove(context.Context, Conn, string) error {
	w.entered <- struct{}{}
	<-w.answer
	return nil
}

func TestClosingHasFourPlacesPerAccount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := waitingRemoval{entered: make(chan struct{}, 6), answer: make(chan struct{})}
		s := NewService(Deps{Remote: w, Clock: kernel.NewFakeClock(time.Time{})})
		var all sync.WaitGroup
		for _, owner := range []kernel.OwnerID{"one", "one", "one", "one", "one", "two"} {
			all.Go(func() {
				ctx, end := s.closingAction(t.Context(), owner)
				defer end()
				if err := s.d.Remote.Remove(ctx, Conn{}, "copy"); err != nil {
					t.Error(err)
				}
			})
		}
		synctest.Wait()
		if got := len(w.entered); got != 5 {
			t.Errorf("%d removals open, want 4 + 1", got)
		}
		close(w.answer)
		all.Wait()
	})
}
