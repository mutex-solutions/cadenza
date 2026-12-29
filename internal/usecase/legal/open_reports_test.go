package legal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A page keeps 20 undecided reports, its files' among them. Further ones are
// counted on the newest, and their answer says so; other pages, and the
// page itself once one is decided, take new ones.
func TestAPageKeepsTwentyOpenReports(t *testing.T) {
	ctx := context.Background()
	s, n, _ := newNotified(t, nil)
	clock := s.d.Clock.(*kernel.FakeClock)
	report := func(path, answer string) ReportOutput {
		t.Helper()
		clock.Advance(time.Second)
		in := abuse()
		in.URL = "https://cadenza.example.com" + path
		out, err := s.Report(ctx, in)
		if err != nil || out.Status != answer {
			t.Fatalf("%s: %+v, %v", path, out, err)
		}
		return out
	}
	var last ReportOutput
	for i := range maxOpen {
		last = report([]string{"/p/abc", fmt.Sprintf("/p/abc/files/%d", i)}[i%2], ReportReceived)
	}
	for _, path := range []string{"/p/abc", "/p/abc/files/new", "/p/abc"} {
		if out := report(path, ReportCounted); out.ID != last.ID {
			t.Fatalf("a further report of %s is answered %+v, want the newest, %s", path, out, last.ID)
		}
	}
	if r, err := s.get(ctx, last.ID); err != nil || r.More != 3 || len(n.repo.reports) != maxOpen {
		t.Fatalf("the newest counts %d, %d kept, %v", r.More, len(n.repo.reports), err)
	}
	if other := report("/p/abcd", ReportReceived); other.ID == last.ID {
		t.Fatal("another page's report was counted on this page")
	}
	if _, err := s.Decide(ctx, last.ID, DecideReportInput{Action: ActionReject}); err != nil {
		t.Fatal(err)
	}
	if again := report("/p/abc", ReportReceived); again.ID == last.ID || len(n.repo.reports) != maxOpen+2 {
		t.Fatalf("after a decision: %+v, %d kept", again, len(n.repo.reports))
	}
	// The email tells about the counted ones too: 19 kept after the first, 3 counted, 2 more.
	s.FinishMail(ctx)
	if len(n.got) != 1 || !slices.Equal(n.more, []int{maxOpen - 1 + 3 + 2}) {
		t.Fatalf("told %d and %v", len(n.got), n.more)
	}
}

// notices sends reports and says how each was answered.
func notices(t *testing.T, s *Service) func(reason, path, details string) (ReportOutput, error) {
	return func(reason, path, details string) (ReportOutput, error) {
		t.Helper()
		s.d.Clock.(*kernel.FakeClock).Advance(time.Second)
		return s.Report(t.Context(), ReportInput{URL: "https://cadenza.example.com" + path, Reason: reason, Name: "Ana",
			Email: "ana@example.com", Details: details, GoodFaith: true, Accurate: true, Signature: "Ana"})
	}
}

// The words of a legal notice are kept, however many reports its page has.
func TestALegalNoticeIsKeptWhenThePageHasManyReports(t *testing.T) {
	s, n, _ := newNotified(t, nil)
	send := notices(t, s)
	for range maxOpen {
		if _, err := send(ReasonOther, "/p/abc", "filler"); err != nil {
			t.Fatal(err)
		}
	}
	for i, reason := range []string{ReasonCopyright, ReasonIllegal} {
		words := "my claim about " + reason
		out, err := send(reason, "/p/abc", words)
		if err != nil || out.Status != ReportReceived {
			t.Fatalf("%s: %+v, %v", reason, out, err)
		}
		if r, err := s.get(t.Context(), out.ID); err != nil || r.Details != words || len(n.repo.reports) != maxOpen+i+1 {
			t.Fatalf("%s: kept %+v, %d in all, %v", reason, r, len(n.repo.reports), err)
		}
	}
	for _, reason := range []string{ReasonMalware, ReasonPhishing, ReasonHarassment, ReasonOther} {
		if out, err := send(reason, "/p/abc", "x"); err != nil || out.Status != ReportCounted {
			t.Errorf("%s: %+v, %v; want it counted", reason, out, err)
		}
	}
	// The email tells about them like about any other: all but the first.
	s.FinishMail(t.Context())
	if len(n.got) != 1 || !slices.Equal(n.more, []int{maxOpen - 1 + 2 + 4}) {
		t.Fatalf("told %d and %v", len(n.got), n.more)
	}
}

// A page keeps 200 undecided legal notices, its files' among them. The sender
// of a further one hears that it was not stored and where to write.
func TestANoticeThatIsNotStoredSaysSo(t *testing.T) {
	s, n, _ := newNotified(t, nil)
	send := notices(t, s)
	var last ReportOutput
	for i := range maxNotices {
		out, err := send([]string{ReasonCopyright, ReasonIllegal}[i%2], []string{"/p/abc", "/p/abc/files/x"}[i/2%2], "claim")
		if err != nil {
			t.Fatalf("notice %d: %v", i+1, err)
		}
		last = out
	}
	for contact, want := range map[string]string{
		"":                                    "the person who runs this server",
		"mailto:help@example.com":             "help@example.com",
		"mailto:help@example.com?subject=Hi":  "help@example.com",
		"https://example.com/help?topic=page": "https://example.com/help?topic=page",
	} {
		s.d.Contact = contact
		for _, reason := range []string{ReasonCopyright, ReasonIllegal} {
			out, err := send(reason, "/p/abc", "one more")
			var e *kernel.Error
			if !errors.As(err, &e) || e.Kind != kernel.KindConflict || !strings.Contains(e.Msg, "not stored") ||
				e.Fix != "send your notice to "+want+" instead" || out != (ReportOutput{}) {
				t.Fatalf("%s with contact %q: %+v, %v", reason, contact, out, err)
			}
		}
	}
	if len(n.repo.reports) != maxNotices {
		t.Fatalf("%d kept", len(n.repo.reports))
	}
	if _, err := send(ReasonCopyright, "/p/abcd", "another page"); err != nil {
		t.Fatalf("another page: %v", err)
	}
	if _, err := s.Decide(t.Context(), last.ID, DecideReportInput{Action: ActionReject}); err != nil {
		t.Fatal(err)
	}
	if _, err := send(ReasonCopyright, "/p/abc", "after a decision"); err != nil {
		t.Fatalf("after a decision: %v", err)
	}
}
