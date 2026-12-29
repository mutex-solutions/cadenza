package storetest

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// ReportedText checks that a reported page's text is kept once a version, with the
// first report about it, and that every report shows it whole, also after the first
// is decided or the page has a new address. kept counts the reports that hold
// a text themselves.
func ReportedText(t *testing.T, s Store, kept func() int) {
	t.Helper()
	repo, want := s.Legal(), map[string]legal.Shown{}
	minute := 0
	add := func(path string, shown legal.Shown) *legal.Report {
		t.Helper()
		minute++
		r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: path, Name: "A", Email: "a@example.com",
			Details: "d", Status: legal.ReportReceived, CreatedAt: t0.Add(time.Duration(minute) * time.Minute), Shown: shown}
		must(t, repo.CreateReport(ctx, r))
		want[r.ID] = shown
		return r
	}
	check := func(when string, texts int) {
		t.Helper()
		if n := kept(); n != texts {
			t.Errorf("%s: %d reports keep a text, want %d", when, n, texts)
		}
		page, err := repo.ListReports(ctx, legal.ReportCursor{}, 100)
		must(t, err)
		if len(page.Reports) != len(want) {
			t.Fatalf("%s: listed %d of %d reports", when, len(page.Reports), len(want))
		}
		for _, r := range page.Reports {
			one, err := repo.GetReport(ctx, r.ID)
			must(t, err)
			if one.Shown != want[r.ID] {
				t.Errorf("%s: report %s about %s shows %.40q of version %d, want %.40q", when, r.ID, r.Path, one.Shown.Summary, one.Shown.Version, want[r.ID].Summary)
			}
			if clip := kernel.ClipChars(want[r.ID].Summary, legal.ListedText+1); r.Shown.Summary != clip {
				t.Errorf("%s: the list has %d bytes of report %s, want %d", when, len(r.Shown.Summary), r.ID, len(clip))
			}
		}
	}
	v1 := legal.Shown{Title: "Page", Summary: strings.Repeat("ế", legal.ListedText+50), Version: 1, At: t0}
	v2 := legal.Shown{Title: "Page", Summary: "Bản hai", Version: 2, At: t0.Add(time.Hour)}
	first := add("/p/abc", v1)
	for range 5 {
		add("/p/abc", v1)
		add("/p/abc/files/f1", v1) // a file's report keeps its page's text
	}
	check("one version", 1)
	add("/p/abc", v2)
	add("/p/abc", v2)
	add("/p/abcd", v1) // another page
	changed := v1
	changed.Summary = "Chữ khác"
	add("/p/abc", changed) // never another text, whatever version it says
	add("/p/abc", legal.Shown{Title: "No text", Version: 3, At: t0})
	add("/s/abc", legal.Shown{})
	add("/s/abc", legal.Shown{})
	check("more versions and pages", 4)

	if dropped, err := repo.DropMissingReport(ctx, first.ID); dropped || err != nil {
		t.Fatalf("a report with a text was dropped: %v, %v", dropped, err)
	}
	first.Status, first.DecidedAt = legal.ReportRejected, t0
	must(t, repo.UpdateReport(ctx, first, legal.ReportReceived))
	add("/p/abc", v1)
	check("the first report is decided", 4)

	must(t, s.Sharing().MoveReports(ctx, "/p/abc", "/p/new"))
	add("/p/new", v1)
	check("the page moved", 4)
}

// ReportsAtOnce stores reports about one page at the same moment, on the
// store alone and as the server does. Each shows the whole text, and the
// server keeps it once.
func ReportsAtOnce(t *testing.T, s Store, kept func() int) {
	t.Helper()
	const n = 12
	shown := legal.Shown{Title: "Page", Summary: "The same words", Version: 1, At: t0}
	store := func(path string, report func(i int) (string, error)) {
		t.Helper()
		ids, errs := make([]string, n), make([]error, n)
		concurrently(n, func(i int) { ids[i], errs[i] = report(i) })
		for i, id := range ids {
			must(t, errs[i])
			if r, err := s.Legal().GetReport(ctx, id); err != nil || r.Shown != shown || r.Path != path {
				t.Errorf("one of %d reports at once: %+v, %v", n, r, err)
			}
		}
	}
	svc, err := legal.NewService(ctx, legal.Deps{Store: s.Legal(), Clock: kernel.NewFakeClock(t0), Log: slog.New(slog.DiscardHandler),
		Hosts: []string{"cadenza.example"}, CheckTarget: func(context.Context, string) (legal.Shown, error) { return shown, nil }})
	must(t, err)
	store("/p/served", func(int) (string, error) {
		out, err := svc.Report(ctx, legal.ReportInput{URL: "https://cadenza.example/p/served", Reason: legal.ReasonOther, Name: "A", Email: "a@example.com", Details: "d"})
		return out.ID, err
	})
	if got := kept(); got != 1 {
		t.Errorf("%d reports keep the text, want 1", got)
	}
	store("/p/stored", func(int) (string, error) {
		r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: "/p/stored", Name: "A", Email: "a@example.com",
			Details: "d", Status: legal.ReportReceived, CreatedAt: t0, Shown: shown}
		return r.ID, s.Legal().CreateReport(ctx, r)
	})
}
