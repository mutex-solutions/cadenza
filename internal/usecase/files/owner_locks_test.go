package files

import (
	"errors"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/media"
)

func (l *ownerLocks) held(owner string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	room := l.active[owner]
	return room != nil && len(room.taken) != 0
}

func TestOwnerLocksKeepWaitersInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDropper(nil, nil)
		l := &d.rooms
		release := d.LockRoom("b")
		room := l.active["b"]
		first, second := make(chan func(), 1), make(chan func(), 1)
		go func() { first <- l.lockAll([]string{"b", "a", "a"}) }()
		synctest.Wait()
		if !l.held("a") || room.refs != 2 || len(first) != 0 {
			t.Fatal("the send should hold a and wait for b")
		}
		go func() { second <- l.lockAll([]string{"a", "b"}) }()
		synctest.Wait()
		if l.active["a"].refs != 2 || room.refs != 2 {
			t.Fatal("the reverse send should wait for a first")
		}
		release()
		unlock := <-first
		synctest.Wait()
		if l.active["b"] != room || room.refs != 1 || !l.held("b") || len(second) != 0 {
			t.Fatal("the waiter lost its lock or another send passed it")
		}
		unlock()
		(<-second)()
		if len(l.active) != 0 {
			t.Fatal("idle locks left after the sends")
		}
	})
}

func TestOwnerLocksReleasedOnRefusal(t *testing.T) {
	s, repo, blobs := newSvc()
	s.UseQuota(&quotaRepo{repo: repo, max: 25})
	refs := []media.FileRef{ref(shaA, 10)}
	uploadAs(t, s, blobs, "o_1", refs[0])
	err := s.ConfirmFor(t.Context(), "o_1", "o_2", refs, func(RecordFiles) error { return errChange })
	if !errors.Is(err, errChange) || len(s.quotaLocks.active) != 0 {
		t.Fatalf("refused change: %v, %d locks left", err, len(s.quotaLocks.active))
	}
}
