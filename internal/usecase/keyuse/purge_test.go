package keyuse_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// purgeMemory is storage with an open request on each of two computers. The
// call named failing doesn't work.
type purgeMemory struct {
	keyuse.Store
	failing string
	locked  []string // computers
	locking func()   // runs with each lock
	deleted bool
}

func (m *purgeMemory) fails(call string) error {
	if m.failing == call {
		return kernel.Internal(errDisk, "%s", call)
	}
	return nil
}

func (m *purgeMemory) InTx(_ context.Context, fn func(keyuse.Repo) error) error {
	return errors.Join(fn(m), m.fails("commit"))
}

func (m *purgeMemory) ComputersWithOpenKeyRequests(context.Context) ([]keyuse.Computer, error) {
	return []keyuse.Computer{{Owner: "o_1", MachineID: "m_1"}, {Owner: "o_2", MachineID: "m_2"}}, m.fails("list")
}

func (m *purgeMemory) CloseOpenKeyRequests(context.Context, string, time.Time) error {
	return m.fails("close")
}

func (m *purgeMemory) DeleteClosedKeyRequests(context.Context, time.Time) (int, error) {
	m.deleted = true
	return 3, m.fails("delete")
}

func (m *purgeMemory) LockRequests(_ context.Context, _ kernel.OwnerID, id string) error {
	m.locked = append(m.locked, id)
	if m.locking != nil {
		m.locking()
	}
	return m.fails("lock " + id)
}

func (m *purgeMemory) OpenKeyRequests(context.Context, kernel.OwnerID, string) ([]*keydomain.Request, error) {
	return nil, m.fails("open requests")
}

func purgeService(s keyuse.Store) *keyuse.Service {
	return keyuse.NewService(keyuse.Deps{Store: s, Clock: kernel.NewFakeClock(start), Server: server})
}

// One computer that can't be settled holds up no other, nor the history that
// is due, and whoever purges hears of it.
func TestPurgeGoesOnAfterAFailure(t *testing.T) {
	for failing, want := range map[string]int{"": 3, "lock m_1": 3, "lock m_2": 3, "open requests": 3} {
		m := &purgeMemory{failing: failing}
		n, err := purgeService(m).Purge(t.Context(), start)
		if n != want || kernel.Is(err, kernel.KindInternal) != (failing != "") || !slices.Equal(m.locked, []string{"m_1", "m_2"}) || !m.deleted {
			t.Errorf("purge while %q fails: %d, %v, went to %v, deleted %t", failing, n, err, m.locked, m.deleted)
		}
	}
}

func TestPurgeSaysWhatItCouldNotDo(t *testing.T) {
	for _, failing := range []string{"list", "delete", "commit"} {
		n, err := purgeService(&purgeMemory{failing: failing}).Purge(t.Context(), start)
		if want := map[string]int{"list": 3}[failing]; !errors.Is(err, errDisk) || n != want {
			t.Errorf("purge while %q fails: %d, %v", failing, n, err)
		}
	}
	for _, failing := range []string{"list", "lock m_1", "lock m_2", "open requests", "commit"} {
		if err := purgeService(&purgeMemory{failing: failing}).Reconcile(t.Context(), start, true); !errors.Is(err, errDisk) {
			t.Errorf("a start with keys on while %q fails: %v", failing, err)
		}
	}
	for _, failing := range []string{"close", "commit"} {
		if err := purgeService(&purgeMemory{failing: failing}).Reconcile(t.Context(), start, false); !errors.Is(err, errDisk) {
			t.Errorf("a start with keys off while %q fails: %v", failing, err)
		}
	}
}

// A server that stops doesn't wait for every computer.
func TestPurgeEndsWithItsServer(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	m := &purgeMemory{locking: stop}
	if err := purgeService(m).Reconcile(ctx, start, true); !errors.Is(err, context.Canceled) || !slices.Equal(m.locked, []string{"m_1"}) {
		t.Errorf("after the first computer the server stopped: %v, went to %v", err, m.locked)
	}
}

// Storage without the calls for purging is an error, not a purge of nothing.
func TestPurgeNeedsItsStorage(t *testing.T) {
	svc := purgeService(&memory{})
	if n, err := svc.Purge(t.Context(), start); !kernel.Is(err, kernel.KindInternal) || n != 0 {
		t.Errorf("purge: %d, %v", n, err)
	}
	for _, on := range []bool{true, false} {
		if err := svc.Reconcile(t.Context(), start, on); !kernel.Is(err, kernel.KindInternal) {
			t.Errorf("a start with keys on %t: %v", on, err)
		}
	}
}
