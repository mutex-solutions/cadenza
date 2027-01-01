package account

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// usedRepo stores files bytes, of which used are in use, and counts the
// readings of them. hold, when set, keeps each reading until it gets a value.
type usedRepo struct {
	Store
	files, used int64
	reads       int
	hold        chan struct{}
}

func (r *usedRepo) MostBytes(context.Context, kernel.OwnerID) (int64, error) { return r.files, nil }

func (r *usedRepo) Usage(ctx context.Context, _ kernel.OwnerID) (Usage, error) {
	r.reads++
	u := Usage{Bytes: r.used, KeptBytes: r.files - r.used}
	if r.hold != nil {
		select {
		case <-r.hold:
		case <-ctx.Done():
			return Usage{}, ctx.Err()
		}
	}
	return u, nil
}

func usedService(r *usedRepo, most int64) *Service {
	return &Service{d: Deps{Store: r, Config: Config{DefaultQuota: Quota{MaxBytes: most}}}}
}

// Twenty who ask while the usage is being read get one more reading, made after
// they asked: what they stored just before is in it.
func TestUsageIsReadOnceForThoseWhoWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &usedRepo{files: 10, used: 10, hold: make(chan struct{})}
		s := usedService(r, 100)
		got := make(chan int64, 21)
		ask := func() {
			u, err := s.Usage(t.Context(), "o_1")
			if err != nil {
				t.Error(err)
			}
			got <- u.Bytes
		}
		go ask()
		synctest.Wait()
		r.files, r.used = 30, 30
		for range 20 {
			go ask()
		}
		synctest.Wait()
		r.hold <- struct{}{}
		if n := <-got; n != 10 {
			t.Errorf("the first reading says %d, want 10", n)
		}
		r.hold <- struct{}{}
		for range 20 {
			if n := <-got; n != 30 {
				t.Errorf("who asked later got %d, want 30", n)
			}
		}
		if r.reads != 2 {
			t.Errorf("%d readings, want 2", r.reads)
		}
		if len(s.used.last) != 0 {
			t.Error("a reading that is over is still kept")
		}
	})
}

// Who gives up, while reading or while waiting, takes nobody else's answer along.
func TestUsageIsReadAgainWhenItsReaderGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &usedRepo{files: 10, used: 10, hold: make(chan struct{})}
		s := usedService(r, 100)
		gone := make(chan error, 2)
		ask := func(ctx context.Context) {
			_, err := s.Usage(ctx, "o_1")
			gone <- err
		}
		reader, stopReader := context.WithCancel(t.Context())
		waiter, stopWaiter := context.WithCancel(t.Context())
		go ask(reader)
		synctest.Wait()
		go ask(waiter) // reads next, once the first is over
		synctest.Wait()
		stays := make(chan Usage, 1)
		go func() {
			u, err := s.Usage(t.Context(), "o_1")
			if err != nil {
				t.Error(err)
			}
			stays <- u
		}()
		synctest.Wait()
		stopWaiter()
		synctest.Wait()
		stopReader()
		synctest.Wait()
		for range 2 {
			if err := <-gone; !errors.Is(err, context.Canceled) {
				t.Errorf("who gave up got %v", err)
			}
		}
		r.hold <- struct{}{}
		if u := <-stays; u.Bytes != 10 {
			t.Errorf("who stayed got %+v", u)
		}
	})
}

// Twenty files of a change are checked against one reading of what is used.
// Near the limit the answer is still exact, and what others stored counts.
func TestAChangeReadsTheUsageOnce(t *testing.T) {
	r := &usedRepo{files: 1000, used: 100}
	s := usedService(r, 1000)
	ctx := s.OneChange(t.Context())
	for i := range int64(20) {
		if err := s.AllowAfter(ctx, "o_1", i*10, 10); err != nil {
			t.Fatalf("file %d: %v", i, err)
		}
		r.files += 10
	}
	if r.reads != 1 {
		t.Errorf("%d readings for 20 files, want 1", r.reads)
	}
	r.files, r.used = r.files+600, r.used+600 // another change of the account
	if err := s.AllowAfter(ctx, "o_1", 200, 100); err != nil {
		t.Errorf("the last that fits: %v", err)
	}
	if err := s.AllowAfter(ctx, "o_1", 200, 101); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("one byte too many: %v", err)
	}
}
