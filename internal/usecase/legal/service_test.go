package legal

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func liveTarget(context.Context, string) error { return nil }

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
		if id, down := s.Disabled(p); !down || id != out.ID {
			t.Errorf("%s: down=%v id=%s", p, down, id)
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
	list, _ := s.List(ctx)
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
