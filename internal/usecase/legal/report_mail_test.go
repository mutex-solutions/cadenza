package legal

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The first report is told at once. Those that follow are told together, with
// their number, at most every 15 minutes; after a quiet time one is told at
// once again.
func TestReportsAreToldTogether(t *testing.T) {
	ctx := context.Background()
	clock, repo := kernel.NewFakeClock(monday), newMemRepo()
	n := &fakeNotifier{repo: repo}
	s, err := NewService(ctx, Deps{CheckTarget: liveTarget, Store: repo, Clock: clock, Log: slog.New(slog.DiscardHandler), Hosts: hosts, Notify: n})
	if err != nil {
		t.Fatal(err)
	}
	report := func(times int) {
		t.Helper()
		for range times {
			if _, err := s.Report(ctx, abuse()); err != nil {
				t.Fatal(err)
			}
		}
	}
	told := func(when string, single int, more ...int) {
		t.Helper()
		s.MailWaiting(ctx)
		if len(n.got) != single || !slices.Equal(n.more, more) {
			t.Fatalf("%s: %d single emails and gathered ones %v, want %d and %v", when, len(n.got), n.more, single, more)
		}
	}
	report(4)
	told("at once", 1)
	clock.Advance(gatherFor - time.Second)
	told("before 15 minutes", 1)
	clock.Advance(time.Second)
	told("after 15 minutes", 1, 3)
	report(1)
	told("right after the gathered email", 1, 3)
	clock.Advance(gatherFor)
	told("15 minutes later", 1, 3, 1)
	clock.Advance(gatherFor)
	report(1)
	told("after a quiet time", 2, 3, 1)
}

// A server that stops tells about the reports still waiting, once.
func TestStoppingTellsAboutWaitingReports(t *testing.T) {
	ctx := context.Background()
	s, n, _ := newNotified(t, nil)
	for range 3 {
		if _, err := s.Report(ctx, abuse()); err != nil {
			t.Fatal(err)
		}
	}
	s.FinishMail(ctx)
	s.FinishMail(ctx)
	if len(n.got) != 1 || !slices.Equal(n.more, []int{2}) {
		t.Fatalf("told = %d, gathered = %v", len(n.got), n.more)
	}
}
