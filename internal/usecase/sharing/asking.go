package sharing

import (
	"context"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// asksAtOnce is how many questions to sources one account has open at once.
// A source that is slow to answer holds a connection for each.
const asksAtOnce = 4

// HostAsksPerMinute leaves room for a connection checked every two seconds
// and a fresh check for each send whose answer was lost.
const HostAsksPerMinute = 60

func newAsking(clock kernel.Clock, limit, open int) asking {
	return asking{minute: newAccountWindow(clock, limit, time.Minute), open: open}
}

// asking counts the open questions to sources by account.
type asking struct {
	open   int
	minute *accountWindow
	mu     sync.Mutex
	by     map[kernel.OwnerID]*askSlots
}

type askSlots struct {
	free chan struct{}
	used int // by those who ask and those who wait
}

// enter counts one action and waits for a place. The caller keeps it
// until the action, with all its questions, is over.
func (a *asking) enter(ctx context.Context, owner kernel.OwnerID, agent bool) (leave func(), err error) {
	if err := a.minute.takeFor(owner, a.minute.limit, agent); err != nil {
		return nil, err
	}
	a.mu.Lock()
	if a.by == nil {
		a.by = map[kernel.OwnerID]*askSlots{}
	}
	s := a.by[owner]
	if s == nil {
		s = &askSlots{free: make(chan struct{}, a.open)}
		a.by[owner] = s
	}
	s.used++
	a.mu.Unlock()
	gone := func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if s.used--; s.used == 0 {
			delete(a.by, owner)
		}
	}
	select {
	case s.free <- struct{}{}:
		return func() { <-s.free; gone() }, nil
	case <-ctx.Done():
		gone()
		return nil, kernel.Unavailable("nobody waits for the source's answer any more: %v", ctx.Err())
	}
}

// An action may ask several questions, including through another service
// method. Count it at its first remote call, never for work done here.
type actionKey struct{}
type askKind uint8

const (
	personAsk askKind = iota
	agentAsk
	closingAsk
)

type sourceAction struct {
	kind                 askKind
	service              *Service
	owner                kernel.OwnerID
	automatic, scheduled bool
	once                 sync.Once
	leave                func()
	err                  error
}

func (s *Service) action(ctx context.Context, owner kernel.OwnerID) (context.Context, func()) {
	return s.startAction(ctx, owner, personAsk)
}

func (s *Service) closingAction(ctx context.Context, owner kernel.OwnerID) (context.Context, func()) {
	return s.startAction(ctx, owner, closingAsk)
}

func (s *Service) startAction(ctx context.Context, owner kernel.OwnerID, kind askKind) (context.Context, func()) {
	if a, ok := ctx.Value(actionKey{}).(*sourceAction); ok && a.service == s && a.owner == owner {
		return ctx, func() {}
	}
	a := &sourceAction{service: s, owner: owner, kind: kind}
	done := s.followHosts(owner)
	return context.WithValue(ctx, actionKey{}, a), func() {
		done()
		if a.leave != nil {
			a.leave()
		}
	}
}

func (s *Service) isClosing(ctx context.Context) bool {
	a, ok := ctx.Value(actionKey{}).(*sourceAction)
	return ok && a.service == s && a.kind == closingAsk
}

func (s *Service) automatic(ctx context.Context, owner kernel.OwnerID) context.Context {
	return context.WithValue(ctx, actionKey{}, &sourceAction{service: s, owner: owner, automatic: true})
}
