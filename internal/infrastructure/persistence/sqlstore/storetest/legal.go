package storetest

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testReports stores a report, takes it down, counters it, and checks the
// list, the takedowns and the counts on the way.
func testReports(t *testing.T, s Store) {
	repo := s.Legal()
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonCopyright, Path: "/p/abc", Name: "Ana", Email: "ana@example.com",
		Details: "my photo", Signature: "Ana Example", Status: legal.ReportReceived, CreatedAt: at,
		Shown: legal.Shown{Title: "Photos", Summary: "All mine", Version: 4, At: at.Add(-time.Hour)}, SeenVersion: 3}
	must(t, repo.CreateReport(ctx, r))
	if open, due, err := repo.CountReports(ctx, at); err != nil || open != 1 || due != 0 {
		t.Fatalf("counts = %d, %d, %v", open, due, err)
	}
	r.Status, r.Note, r.DecidedAt = legal.ReportDisabled, "checked", at
	must(t, repo.UpdateReport(ctx, r, legal.ReportReceived))
	if err := repo.UpdateReport(ctx, r, legal.ReportReceived); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("second update from received: %v", err)
	}
	down, err := repo.DisablingReports(ctx)
	if err != nil || len(down) != 1 || down[0] != (legal.Takedown{ReportID: r.ID, Path: "/p/abc", Status: legal.ReportDisabled}) {
		t.Fatalf("takedowns = %v, %v", down, err)
	}
	if _, err := repo.GetReport(ctx, kernel.NewID("rp")); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing report: %v", err)
	}
	checkCounter(t, repo, r, at)
}

// checkCounter stores a counter-notice on a disabled report r and checks it
// reads back and counts as due once its waiting period ends.
func checkCounter(t *testing.T, repo legal.Repo, r *legal.Report, at time.Time) {
	t.Helper()
	restore := at.AddDate(0, 0, 14)
	r.Status = legal.ReportCountered
	r.Counter = &legal.Counter{Name: "Bo", Email: "bo@example.com", Address: "1 Road", Details: "mine",
		Signature: "Bo", At: at, RestoreAfter: restore}
	must(t, repo.UpdateReport(ctx, r, legal.ReportDisabled))
	got, err := repo.GetReport(ctx, r.ID)
	if err != nil || got.Status != legal.ReportCountered || got.Note != "checked" || !got.DecidedAt.Equal(at) ||
		got.Counter == nil || got.Counter.Address != "1 Road" || !got.Counter.RestoreAfter.Equal(restore) {
		t.Fatalf("stored = %+v (counter %+v), %v", got, got.Counter, err)
	}
	if got.Shown != r.Shown || got.SeenVersion != 3 {
		t.Fatalf("what the page showed = %+v, seen %d; want %+v, seen 3 (a decision keeps it)", got.Shown, got.SeenVersion, r.Shown)
	}
	if open, due, _ := repo.CountReports(ctx, restore); open != 0 || due != 1 {
		t.Fatalf("counts after the wait = %d, %d", open, due)
	}
	if open, due, _ := repo.CountReports(ctx, restore.Add(-time.Millisecond)); open != 0 || due != 0 {
		t.Fatalf("counts before the wait ends = %d, %d", open, due)
	}
}

// testReportList lists newest first and honours the limit.
func testReportList(t *testing.T, s Store) {
	repo := s.Legal()
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	var ids []string
	for i := range 3 {
		r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: "/p/x", Name: "A", Email: "a@example.com",
			Details: "d", Status: legal.ReportReceived, CreatedAt: at.Add(time.Duration(i) * time.Minute)}
		must(t, repo.CreateReport(ctx, r))
		ids = append(ids, r.ID)
	}
	list, err := repo.ListReports(ctx, 2)
	if err != nil || len(list) != 2 || list[0].ID != ids[2] || list[1].ID != ids[1] || list[0].Counter != nil ||
		list[0].Shown != (legal.Shown{}) {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

// testLongReport keeps the longest canvas whole, and lists only its beginning
// (one character more than the list shows, so it is known to be cut).
func testLongReport(t *testing.T, s Store) {
	repo := s.Legal()
	r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: "/p/x", Name: "A", Email: "a@example.com",
		Details: "d", Status: legal.ReportReceived, CreatedAt: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
		Shown: legal.Shown{Title: "Long", Summary: strings.Repeat("ế", library.MaxCanvasBody), Version: 1}}
	must(t, repo.CreateReport(ctx, r))
	got, err := repo.GetReport(ctx, r.ID)
	must(t, err)
	if got.Shown.Summary != r.Shown.Summary {
		t.Fatalf("kept %d of %d bytes", len(got.Shown.Summary), len(r.Shown.Summary))
	}
	list, err := repo.ListReports(ctx, 5)
	must(t, err)
	if want := strings.Repeat("ế", legal.ListedText+1); len(list) != 1 || list[0].Shown.Summary != want {
		t.Fatalf("listed %d reports, the first with %d bytes; want %d", len(list), len(list[0].Shown.Summary), len(want))
	}
}

// testTerms records acceptances; accepting twice keeps the first time.
func testTerms(t *testing.T, s Store) {
	repo := s.Legal()
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	if v, _, err := repo.AcceptedTerms(ctx, "owner"); err != nil || v != "" {
		t.Fatalf("nothing accepted yet: %q, %v", v, err)
	}
	must(t, repo.AcceptTerms(ctx, "owner", "2026-12", at))
	must(t, repo.AcceptTerms(ctx, "owner", "2026-12", at.Add(time.Hour)))
	if v, got, err := repo.AcceptedTerms(ctx, "owner"); err != nil || v != "2026-12" || !got.Equal(at) {
		t.Fatalf("accepted %q at %v, %v", v, got, err)
	}
	must(t, repo.AcceptTerms(ctx, "owner", "2027-03", at.AddDate(0, 3, 0)))
	if v, _, _ := repo.AcceptedTerms(ctx, "owner"); v != "2027-03" {
		t.Fatalf("latest = %q", v)
	}
}
