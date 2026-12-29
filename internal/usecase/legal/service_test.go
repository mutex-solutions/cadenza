package legal

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

var page = Shown{Title: "Prize", Summary: "Type your password", Version: 3, At: monday.Add(-time.Hour)}

func liveTarget(context.Context, string) (Shown, error) { return page, nil }

func newService(t *testing.T, terms string) (*Service, *memRepo, *kernel.FakeClock) {
	t.Helper()
	repo, clock := newMemRepo(), kernel.NewFakeClock(monday)
	s, err := NewService(context.Background(), Deps{CheckTarget: liveTarget, Store: repo,
		Clock: clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Hosts: hosts, TermsVersion: terms})
	if err != nil {
		t.Fatal(err)
	}
	return s, repo, clock
}

// A shared list checks every link. With no takedowns there is no path to match.
func TestNoTakedownsNeedsNoLinkParsing(t *testing.T) {
	s, _, _ := newService(t, "")
	var down bool
	allocs := testing.AllocsPerRun(100, func() { down = s.Down("https://cadenza.example.com/s/shared-copy") })
	if down || allocs != 0 {
		t.Errorf("empty takedown list: down=%t, %g allocations per link", down, allocs)
	}
}

func TestTakedownDisablesThePathAndWhatIsUnderIt(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "")
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	if _, down := s.Disabled("/p/abc"); down {
		t.Fatal("a report alone took the content down")
	}
	if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/p/abc", "/p/abc/", "/p/abc/file.png", "p/abc"} {
		if d, down := s.Disabled(p); !down || d.ReportID != out.ID {
			t.Errorf("%s: down=%v id=%s", p, down, d.ReportID)
		}
	}
	for _, p := range []string{"/p/abcd", "/p", "/", "/p/ab"} {
		if _, down := s.Disabled(p); down {
			t.Errorf("%s is down too", p)
		}
	}
	if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionRestore}); err != nil {
		t.Fatal(err)
	}
	if _, down := s.Disabled("/p/abc"); down {
		t.Fatal("restored content is still down")
	}
}

// Only a counter-notice can be set aside.
func TestNothingToOpenAgainWithoutACounterNotice(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "")
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	for _, next := range []string{ActionDisable, ActionUphold} {
		if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionReopen}); !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("before %s: %v", next, err)
		}
		if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: next}); err != nil {
			t.Fatal(err)
		}
	}
}

// The operator sets aside a counter-notice that came from the wrong person: the
// content stays down, takes another counter-notice, and waits from that one on.
func TestACounterNoticeIsOpenedAgain(t *testing.T) {
	ctx := context.Background()
	s, _, clock := newService(t, "")
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	reopen := DecideReportInput{Action: ActionReopen}
	if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable}); err != nil {
		t.Fatal(err)
	}
	wrong := counter()
	wrong.Name = "Mallory"
	if _, err := s.Counter(ctx, out.ID, wrong); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second is another tab's
		r, err := s.Decide(ctx, out.ID, reopen)
		if err != nil || r.Status != ReportDisabled || r.Counter == nil || r.Counter.Name != "Mallory" {
			t.Fatalf("opened again = %+v, %v", r, err)
		}
	}
	if d, down := s.Disabled("/p/abc"); !down || !d.TakesCounter() {
		t.Fatalf("down=%v takes a counter-notice=%v", down, d.TakesCounter())
	}
	clock.Advance(72 * time.Hour)
	again, err := s.Counter(ctx, out.ID, counter())
	if want := kernel.Millis(AddBusinessDays(monday.Add(72*time.Hour), WaitBusinessDays)); err != nil || again.RestoreAfter != want {
		t.Fatalf("the second counter-notice = %+v, %v; want %d", again, err, want)
	}
	if r, err := s.get(ctx, out.ID); err != nil || r.Counter.Name != counter().Name {
		t.Fatalf("kept %+v, %v", r.Counter, err)
	}
}

// A counter-notice that was set aside still stands on the report: the content
// comes back once the reporter had the waiting period, not before.
func TestACounterNoticeSetAsideKeepsItsWaitingPeriod(t *testing.T) {
	ctx := context.Background()
	s, _, clock := newService(t, "")
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	decide := func(action string) (OperatorReport, error) {
		return s.Decide(ctx, out.ID, DecideReportInput{Action: action})
	}
	if _, err := decide(ActionDisable); err != nil {
		t.Fatal(err)
	}
	answered, err := s.Counter(ctx, out.ID, counter())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decide(ActionReopen); err != nil {
		t.Fatal(err)
	}
	_, err = decide(ActionRestore)
	if _, down := s.Disabled("/p/abc"); !down || !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "waiting period") {
		t.Fatalf("restored at once: down=%v, %v", down, err)
	}
	clock.Advance(time.UnixMilli(answered.RestoreAfter).Sub(clock.Now()))
	if r, err := decide(ActionRestore); err != nil || r.Status != ReportRestored {
		t.Fatalf("after the waiting period: %+v, %v", r, err)
	}
}

// What is down says whether its report still takes a counter-notice: not
// once one was sent, nor once the operator keeps it down for good. Of two
// reports about one path, the one that still takes one counts.
func TestDisabledSaysWhetherACounterNoticeIsTaken(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "")
	takeDown := func() string {
		t.Helper()
		out, err := s.Report(ctx, abuse())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable}); err != nil {
			t.Fatal(err)
		}
		return out.ID
	}
	want := func(id string, takes bool) {
		t.Helper()
		if d, down := s.Disabled("/p/abc"); !down || d.TakesCounter() != takes || (id != "" && d.ReportID != id) {
			t.Fatalf("down %v by %+v, want report %q and takes counter %v", down, d, id, takes)
		}
	}
	first := takeDown()
	want(first, true)
	if _, err := s.Counter(ctx, first, counter()); err != nil {
		t.Fatal(err)
	}
	want(first, false)
	second := takeDown()
	want(second, true)
	if _, err := s.Decide(ctx, second, DecideReportInput{Action: ActionUphold}); err != nil {
		t.Fatal(err)
	}
	want("", false)
}

func TestDisabledSurvivesARestart(t *testing.T) {
	ctx := context.Background()
	s, repo, clock := newService(t, "")
	out, _ := s.Report(ctx, abuse())
	_, _ = s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable})
	again, err := NewService(ctx, Deps{CheckTarget: liveTarget, Store: repo,
		Clock: clock, Log: s.d.Log, Hosts: hosts})
	if err != nil {
		t.Fatal(err)
	}
	if _, down := again.Disabled("/p/abc"); !down {
		t.Fatal("a new server forgot the takedown")
	}
}

func TestCountsAndList(t *testing.T) {
	ctx := context.Background()
	s, _, clock := newService(t, "")
	_, _ = s.Report(ctx, abuse())
	b, _ := s.Report(ctx, copyright())
	_, _ = s.Decide(ctx, b.ID, DecideReportInput{Action: ActionDisable})
	c, err := s.Counter(ctx, b.ID, counter())
	if err != nil || c.Status != ReportCountered {
		t.Fatalf("counter: %+v, %v", c, err)
	}
	if open, due, _ := s.Counts(ctx); open != 1 || due != 0 {
		t.Fatalf("counts = %d, %d", open, due)
	}
	clock.Advance(15 * 24 * time.Hour)
	if open, due, _ := s.Counts(ctx); open != 1 || due != 1 {
		t.Fatalf("counts after the wait = %d, %d", open, due)
	}
	list, _ := s.List(ctx, ReportsQuery{})
	if len(list.Reports) != 2 {
		t.Fatalf("list = %+v", list)
	}
	for _, r := range list.Reports {
		if r.ID == b.ID && (r.Counter == nil || r.DecidedAt == 0) {
			t.Fatalf("countered report = %+v", r)
		}
	}
}

func TestUnknownReportIsNotFound(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "")
	for _, id := range []string{"nope", kernel.NewID("rp"), kernel.NewID("t")} {
		if _, err := s.Counter(ctx, id, counter()); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s: %v", id, err)
		}
	}
}

func TestTermsMustMatchTheCurrentVersion(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "2026-12")
	for _, v := range []string{"", "2026-01"} {
		if err := s.CheckTerms(v); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("accepted %q: %v", v, err)
		}
	}
	if err := s.CheckTerms("2026-12"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTerms(ctx, OwnerSubject); err != nil {
		t.Fatal(err)
	}
	if v, at, _ := s.AcceptedTerms(ctx, OwnerSubject); v != "2026-12" || !at.Equal(monday) {
		t.Fatalf("accepted %q at %v", v, at)
	}
}

func TestNoTermsMeansNothingToAccept(t *testing.T) {
	ctx := context.Background()
	s, repo, _ := newService(t, "")
	if err := s.CheckTerms(""); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTerms(ctx, OwnerSubject); err != nil || len(repo.terms) != 0 {
		t.Fatalf("recorded without terms: %v, %v", err, repo.terms)
	}
}

// The readers are told when content goes down and when it comes back, not
// when it stays as it was; a takedown stands when telling them fails.
func TestReadersAreToldWhenContentGoesDownOrComesBack(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "")
	var told []string
	s.d.TellReaders = func(_ context.Context, path string) error {
		told = append(told, path)
		return kernel.NotFound("no such page")
	}
	step := func(id, action string, want int) {
		t.Helper()
		if _, err := s.Decide(ctx, id, DecideReportInput{Action: action}); err != nil {
			t.Fatal(err)
		}
		if len(told) != want {
			t.Fatalf("after %s: told %v, want %d times", action, told, want)
		}
	}
	report := func() string {
		t.Helper()
		out, err := s.Report(ctx, abuse())
		if err != nil {
			t.Fatal(err)
		}
		return out.ID
	}
	step(report(), ActionReject, 0)
	id := report()
	step(id, ActionDisable, 1)
	step(id, ActionRestore, 2)
	id = report()
	step(id, ActionDisable, 3)
	step(id, ActionUphold, 3)
}

// A second tab, or another admin, that makes the decision a report already
// has is told it stands and changes nothing; any other is told in words where
// the report stands.
func TestTheSameDecisionTwiceIsOneDecision(t *testing.T) {
	ctx := context.Background()
	s, n, told, _ := newTold(t, nil, nil)
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ action, status string }{{ActionDisable, ReportDisabled}, {ActionRestore, ReportRestored}} {
		for _, note := range []string{"first", "second"} {
			got, err := s.Decide(ctx, out.ID, DecideReportInput{Action: step.action, Note: note})
			if err != nil || got.Status != step.status || got.Note != "first" {
				t.Fatalf("%s, %s time: %+v, %v", step.action, note, got, err)
			}
		}
	}
	if len(*told) != 1 || len(n.down) != 1 {
		t.Errorf("one takedown was told %d times and emailed %d times", len(*told), len(n.down))
	}
	_, err = s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable})
	if !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "the content was restored already") {
		t.Fatalf("taking down a restored page: %v", err)
	}
}
