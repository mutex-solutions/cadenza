package legal

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Reports about private links that show nothing share one limit: a further one
// is answered like any other and takes the place of the oldest, an ordinary
// report before a legal notice. What shows something keeps every report.
func TestReportsAboutNothingShareOneLimit(t *testing.T) {
	s, n, logs := newNotified(t, nil)
	live := map[string]bool{"/s/real": true}
	s.d.CheckTarget = func(_ context.Context, path string) (Shown, error) {
		if live[path] {
			return Shown{Version: 1, At: monday}, nil
		}
		return Shown{}, kernel.NotFound("no such page")
	}
	send := notices(t, s)
	report := func(reason, path string) string {
		t.Helper()
		out, err := send(reason, path, "words")
		if err != nil || out.Status != ReportReceived {
			t.Fatalf("%s: %+v, %v", path, out, err)
		}
		if _, err := s.get(t.Context(), out.ID); err != nil {
			t.Fatalf("%s is not stored: %v", path, err)
		}
		return out.ID
	}
	kept := map[string]string{
		"a real page's":                  report(ReasonOther, "/s/real"),
		"a legal notice":                 report(ReasonCopyright, "/s/claimed"),
		"one whose page shows again":     report(ReasonOther, "/s/later"),
		"a decided one about no address": report(ReasonOther, "/s/decided"),
	}
	if _, err := s.Decide(t.Context(), kept["a decided one about no address"], DecideReportInput{Action: ActionReject}); err != nil {
		t.Fatal(err)
	}
	live["/s/later"] = true
	oldest := report(ReasonOther, "/s/first")
	for i := range maxMissing + 20 {
		report(ReasonOther, fmt.Sprintf("/s/made-up-%d", i))
	}
	kept["the newest page's"] = report(ReasonOther, "/s/real")
	if _, err := s.get(t.Context(), oldest); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("the oldest about nothing: %v, want it dropped", err)
	}
	saysWhatWasDropped(t, logs.String())
	for range maxNotices {
		report(ReasonIllegal, "/s/one-address")
	}
	if _, err := send(ReasonIllegal, "/s/one-address", "one more"); !kernel.HasReason(err, kernel.ReasonTooMany) {
		t.Errorf("one notice too many about an address that shows nothing: %v, want what a real page answers", err)
	}
	for what, id := range kept {
		if _, err := s.get(t.Context(), id); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	// Besides them: the two about the real page, the decided one and the one whose page shows again.
	if want := maxMissing + 4; len(n.repo.reports) != want {
		t.Errorf("%d reports kept, want %d", len(n.repo.reports), want)
	}
}

func saysWhatWasDropped(t *testing.T, log string) {
	t.Helper()
	if !strings.Contains(log, "a report was dropped") || !strings.Contains(log, `page="private link"`) || strings.Contains(log, "/s/first") {
		t.Error("the log doesn't say what was dropped, or names its address")
	}
}

// countingRepo counts the store's calls.
type countingRepo struct {
	Repo
	calls int
}

func (c *countingRepo) CreateReport(ctx context.Context, r *Report) error {
	c.calls++
	return c.Repo.CreateReport(ctx, r)
}

func (c *countingRepo) OpenReportsOf(ctx context.Context, page string, limit int) ([]string, error) {
	c.calls++
	return c.Repo.OpenReportsOf(ctx, page, limit)
}

func (c *countingRepo) MissingReports(ctx context.Context, limit int) ([]Report, error) {
	c.calls++
	return c.Repo.MissingReports(ctx, limit)
}

func (c *countingRepo) CountMissingReports(ctx context.Context, limit int) (int, error) {
	c.calls++
	return c.Repo.CountMissingReports(ctx, limit)
}

func (c *countingRepo) MissingReportsAfter(ctx context.Context, at time.Time, id string, limit int) ([]Report, error) {
	c.calls++
	return c.Repo.MissingReportsAfter(ctx, at, id, limit)
}

func (c *countingRepo) ReportShows(ctx context.Context, id, path string, at time.Time) error {
	c.calls++
	return c.Repo.ReportShows(ctx, id, path, at)
}

func (c *countingRepo) DropMissingReport(ctx context.Context, id string) (bool, error) {
	c.calls++
	return c.Repo.DropMissingReport(ctx, id)
}

// Reports whose addresses show something by now leave the limit of those that
// show nothing: all are kept, new ones have room again up to the same limit,
// and no report has to look at more than a few others.
func TestAReportWhoseAddressShowsLaterLeavesTheLimit(t *testing.T) {
	for name, reason := range map[string]string{"ordinary": ReasonOther, "legal notices": ReasonCopyright} {
		t.Run(name, func(t *testing.T) {
			s, n, _ := newNotified(t, nil)
			store := &countingRepo{Repo: n.repo}
			s.d.Store = store
			later, looks := false, 0
			s.d.CheckTarget = func(_ context.Context, path string) (Shown, error) {
				looks++
				if later && strings.HasPrefix(path, "/s/later-") {
					return Shown{Version: 1}, nil // also when nothing says since when
				}
				return Shown{}, kernel.NotFound("no such page")
			}
			send := notices(t, s)
			var shown []string
			for i := range maxMissing {
				out, err := send(reason, fmt.Sprintf("/s/later-%d", i), "words")
				if err != nil {
					t.Fatal(err)
				}
				shown = append(shown, out.ID)
			}
			later = true
			for i := range maxMissing + 50 {
				looks, store.calls = 0, 0
				if _, err := send(ReasonOther, fmt.Sprintf("/s/made-up-%d", i), "words"); err != nil {
					t.Fatal(err)
				}
				if looks > 10 || store.calls > 12 {
					t.Fatalf("report %d looked at %d addresses and called the store %d times", i, looks, store.calls)
				}
				if i%25 != 0 && i < maxMissing-5 {
					continue // listing them all each time is slow
				}
				if left, _ := n.repo.MissingReports(t.Context(), 2*maxMissing); len(left) > maxMissing {
					t.Fatalf("after report %d, %d reports count as about nothing, want at most %d", i, len(left), maxMissing)
				}
			}
			keptAsOthers(t, s, shown)
			if want := 2 * maxMissing; len(n.repo.reports) != want {
				t.Errorf("%d reports kept, want %d", len(n.repo.reports), want)
			}
		})
	}
}

// keptAsOthers checks that the reports are stored, no longer count as about
// nothing, and look to an admin as they did before.
func keptAsOthers(t *testing.T, s *Service, ids []string) {
	t.Helper()
	for _, id := range ids {
		r, err := s.get(t.Context(), id)
		if err != nil {
			t.Fatalf("a report whose address shows something: %v", err)
		}
		if r.aboutNothing() {
			t.Fatalf("%s still counts as about nothing", r.Path)
		}
		if out := toSpec(*r); out.Shown != nil || out.Status != ReportReceived {
			t.Fatalf("an admin sees %+v, want what they saw before", out)
		}
	}
}

// Too many reports about nothing from before go a few at a time.
func TestTooManyReportsAboutNothingBecomeFewer(t *testing.T) {
	s, n, _ := newNotified(t, nil)
	s.d.CheckTarget = func(context.Context, string) (Shown, error) { return Shown{}, kernel.NotFound("no such page") }
	for i := range maxMissing + 40 {
		r := &Report{ID: kernel.NewID("rp"), Reason: ReasonOther, Path: fmt.Sprintf("/s/old-%d", i), Status: ReportReceived, CreatedAt: monday}
		if err := n.repo.CreateReport(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	send := notices(t, s)
	for i := range 40 {
		if _, err := send(ReasonOther, fmt.Sprintf("/s/new-%d", i), "words"); err != nil {
			t.Fatal(err)
		}
	}
	if len(n.repo.reports) != maxMissing {
		t.Errorf("%d reports kept, want %d", len(n.repo.reports), maxMissing)
	}
}

// A report that arrived before its address showed anything is about the same
// lasting address then as one that arrives now.
func TestAReportWhoseAddressShowsLaterIsAboutTheLastingOne(t *testing.T) {
	s, n, _ := newNotified(t, nil)
	live := false
	s.d.CheckTarget = func(_ context.Context, path string) (Shown, error) {
		if live && path == "/s/link/files/x" {
			return Shown{Version: 1, At: monday, Path: "/s/copy/files/x"}, nil
		}
		return Shown{}, kernel.NotFound("no such page")
	}
	send := notices(t, s)
	first, err := send(ReasonOther, "/s/link/files/x", "words")
	if err != nil {
		t.Fatal(err)
	}
	live = true
	for i := range maxMissing {
		if _, err := send(ReasonOther, fmt.Sprintf("/s/made-up-%d", i), "words"); err != nil {
			t.Fatal(err)
		}
	}
	if got := n.repo.reports[first.ID]; got.Path != "/s/copy/files/x" {
		t.Errorf("the report is about %q, want the copy's own address", got.Path)
	}
}
