package legal

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A page keeps 20 undecided reports, its files' among them. Further ones are
// answered like any other and counted on the newest; other pages, and the
// page itself once one is decided, take new ones.
func TestAPageKeepsTwentyOpenReports(t *testing.T) {
	ctx := context.Background()
	s, n, _ := newNotified(t, nil)
	clock := s.d.Clock.(*kernel.FakeClock)
	report := func(path string) ReportOutput {
		t.Helper()
		clock.Advance(time.Second)
		in := abuse()
		in.URL = "https://cadenza.example.com" + path
		out, err := s.Report(ctx, in)
		if err != nil || out.Status != ReportReceived {
			t.Fatalf("%s: %+v, %v", path, out, err)
		}
		return out
	}
	var last ReportOutput
	for i := range maxOpen {
		last = report([]string{"/p/abc", fmt.Sprintf("/p/abc/files/%d", i)}[i%2])
	}
	for _, path := range []string{"/p/abc", "/p/abc/files/new", "/p/abc"} {
		if out := report(path); out.ID != last.ID {
			t.Fatalf("a further report of %s is answered %+v, want the newest, %s", path, out, last.ID)
		}
	}
	if r, err := s.get(ctx, last.ID); err != nil || r.More != 3 || len(n.repo.reports) != maxOpen {
		t.Fatalf("the newest counts %d, %d kept, %v", r.More, len(n.repo.reports), err)
	}
	if other := report("/p/abcd"); other.ID == last.ID {
		t.Fatal("another page's report was counted on this page")
	}
	if _, err := s.Decide(ctx, last.ID, DecideReportInput{Action: ActionReject}); err != nil {
		t.Fatal(err)
	}
	if again := report("/p/abc"); again.ID == last.ID || len(n.repo.reports) != maxOpen+2 {
		t.Fatalf("after a decision: %+v, %d kept", again, len(n.repo.reports))
	}
	// The email tells about the counted ones too: 19 kept after the first, 3 counted, 2 more.
	s.FinishMail(ctx)
	if len(n.got) != 1 || !slices.Equal(n.more, []int{maxOpen - 1 + 3 + 2}) {
		t.Fatalf("told %d and %v", len(n.got), n.more)
	}
}
