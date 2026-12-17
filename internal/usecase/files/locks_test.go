package files

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// lockFilesTimes runs LockFiles on shas in a goroutine and returns its
// unlock, failing if it deadlocks.
func lockFilesTimes(t *testing.T, d *Dropper, shas []string) func() {
	t.Helper()
	got := make(chan func(), 1)
	go func() { got <- d.LockFiles(shas) }()
	select {
	case unlock := <-got:
		return unlock
	case <-time.After(2 * time.Second):
		t.Fatal("LockFiles deadlocked")
		return nil
	}
}

// validShas returns n distinct 64-character lowercase hex hashes.
func validShas(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%064x", i)
	}
	return out
}

// Two different hashes on the same stripe are locked once, not twice.
func TestLockFilesCollidingStripes(t *testing.T) {
	var l shaLocks
	first, second := "", ""
	for _, sha := range validShas(1000) {
		if first == "" {
			first = sha
			continue
		}
		if l.stripe(sha) == l.stripe(first) {
			second = sha
			break
		}
	}
	if second == "" {
		t.Fatal("no colliding hashes found")
	}
	d := NewDropper(nil, nil)
	unlock := lockFilesTimes(t, d, []string{first, second})
	unlock()
}

// More distinct hashes than stripes repeat stripes; each stripe is locked
// once and the call returns.
func TestLockFilesMoreThanStripes(t *testing.T) {
	d := NewDropper(nil, nil)
	shas := validShas(shaStripeCount*2 + 1)
	unlock := lockFilesTimes(t, d, shas)
	unlock()
}

// Concurrent LockFiles calls on overlapping hashes in different input
// orders all finish: stripes are always locked in the same order.
func TestLockFilesConcurrentCallsDoNotDeadlock(t *testing.T) {
	d := NewDropper(nil, nil)
	shas := validShas(shaStripeCount + 10)
	reversed := make([]string, len(shas))
	for i := range shas {
		reversed[len(shas)-1-i] = shas[i]
	}
	var wg sync.WaitGroup
	done := make(chan struct{})
	for i := range 8 {
		wg.Add(1)
		go func(reverse bool) {
			defer wg.Done()
			list := shas
			if reverse {
				list = reversed
			}
			for range 20 {
				unlock := d.LockFiles(list)
				unlock()
			}
		}(i%2 == 0)
	}
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("concurrent LockFiles calls deadlocked")
	}
}

// LockFiles holds the lock on a colliding stripe until its unlock runs.
func TestLockFilesHoldsCollidingStripe(t *testing.T) {
	var l shaLocks
	first, second := "", ""
	for _, sha := range validShas(1000) {
		if first == "" {
			first = sha
			continue
		}
		if l.stripe(sha) == l.stripe(first) {
			second = sha
			break
		}
	}
	d := NewDropper(nil, nil)
	unlock := lockFilesTimes(t, d, []string{first, second})
	locked := make(chan func(), 1)
	go func() { locked <- d.Lock(second) }()
	select {
	case other := <-locked:
		other()
		t.Fatal("the colliding stripe was not held")
	case <-time.After(20 * time.Millisecond):
	}
	unlock()
	select {
	case other := <-locked:
		other()
	case <-time.After(2 * time.Second):
		t.Fatal("the colliding stripe was not released")
	}
}
