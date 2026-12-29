package storetest

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// mostMissing is how many reports about addresses that show nothing the server keeps.
const mostMissing = 500

// addReport stores r with a new id and what every report has.
func addReport(t *testing.T, repo legal.Repo, r legal.Report) string {
	t.Helper()
	r.ID, r.Name, r.Email, r.Details = kernel.NewID("rp"), "A", "a@example.com", "d"
	must(t, repo.CreateReport(ctx, &r))
	return r.ID
}

// testMissingReportsInTurn counts the reports testMissingReports lists, and
// reads them oldest first, whatever their reason.
func testMissingReportsInTurn(t *testing.T, s Store) {
	repo := s.Legal()
	add := func(second int, reason, status string) string {
		return addReport(t, repo, legal.Report{Path: "/s/a", Reason: reason, Status: status, CreatedAt: t0.Add(time.Duration(second) * time.Second)})
	}
	notice := add(1, legal.ReasonCopyright, legal.ReportReceived)
	twins := []string{add(2, legal.ReasonOther, legal.ReportReceived), add(2, legal.ReasonIllegal, legal.ReportReceived)}
	slices.Sort(twins) // in the same millisecond
	add(3, legal.ReasonOther, legal.ReportRejected)
	last := add(4, legal.ReasonOther, legal.ReportReceived)
	want := []string{notice, twins[0], twins[1], last}
	for limit, count := range map[int]int{2: 2, 10: len(want)} {
		if n, err := repo.CountMissingReports(ctx, limit); err != nil || n != count {
			t.Fatalf("counted up to %d: %d, %v; want %d", limit, n, err, count)
		}
	}
	var at time.Time
	id := ""
	for i, want := range want {
		next, err := repo.MissingReportsAfter(ctx, at, id, 1)
		if err != nil || len(next) != 1 || next[0].ID != want || next[0].Path != "/s/a" {
			t.Fatalf("report %d in turn: %+v, %v; want %s", i, next, err, want)
		}
		at, id = next[0].CreatedAt, next[0].ID
	}
	if next, err := repo.MissingReportsAfter(ctx, at, id, 5); err != nil || len(next) != 0 {
		t.Fatalf("after the last: %+v, %v", next, err)
	}
}

// testReportShows: a report whose address shows something by now is about the
// lasting address and none about nothing any more. Any other stays as it is.
func testReportShows(t *testing.T, s Store) {
	repo := s.Legal()
	for name, tc := range map[string]struct {
		path, status string
		shown        legal.Shown
		changes      bool
	}{
		"showed nothing":        {"/s/a/files/x", legal.ReportReceived, legal.Shown{}, true},
		"showed a version":      {"/s/b", legal.ReportReceived, legal.Shown{Version: 1, At: t0}, false},
		"showed something else": {"/s/l/c", legal.ReportReceived, legal.Shown{At: t0}, false},
		"a public page":         {"/p/d", legal.ReportReceived, legal.Shown{}, false},
		"is decided":            {"/s/e", legal.ReportRejected, legal.Shown{}, false},
	} {
		id := addReport(t, repo, legal.Report{Path: tc.path, Reason: legal.ReasonOther, Status: tc.status, CreatedAt: t0, Shown: tc.shown})
		want, err := repo.GetReport(ctx, id)
		must(t, err)
		if tc.changes {
			want.Path, want.Shown.At = "/s/lasting/files/x", t0.Add(time.Hour)
		}
		must(t, repo.ReportShows(ctx, id, "/s/lasting/files/x", t0.Add(time.Hour)))
		if got, err := repo.GetReport(ctx, id); err != nil || *got != *want {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, want)
		}
		if ids, err := repo.OpenReportsOf(ctx, "/s/lasting", 5); tc.changes && (err != nil || !slices.Equal(ids, []string{id})) {
			t.Errorf("%s: the page's reports are %v, %v", name, ids, err)
		}
		if dropped, err := repo.DropMissingReport(ctx, id); err != nil || dropped {
			t.Errorf("%s: dropped %v, %v", name, dropped, err)
		}
	}
	if n, err := repo.CountMissingReports(ctx, 10); err != nil || n != 0 {
		t.Errorf("%d reports about nothing are left, %v", n, err)
	}
}

// testMissingReportsAtOnce fills the room of the reports about addresses that
// show nothing. The oldest hundred addresses show something later, and new
// reports arrive several at the same moment: those hundred are all kept, and
// never more than the limit count as about nothing.
func testMissingReportsAtOnce(t *testing.T, s Store) {
	repo := s.Legal()
	const shownLater, atOnce, rounds = 100, 4, 32
	for i := range mostMissing {
		path := fmt.Sprintf("/s/later-%d", i)
		if i >= shownLater {
			path = fmt.Sprintf("/s/never-%d", i)
		}
		addReport(t, repo, legal.Report{Reason: legal.ReasonOther, Path: path, Status: legal.ReportReceived, CreatedAt: t0.Add(time.Duration(i) * time.Second)})
	}
	svc, err := legal.NewService(ctx, legal.Deps{Store: repo, Clock: kernel.NewFakeClock(t0.Add(time.Hour)), Log: slog.New(slog.DiscardHandler),
		Hosts: []string{"cadenza.example"}, CheckTarget: func(_ context.Context, path string) (legal.Shown, error) {
			if strings.HasPrefix(path, "/s/later-") {
				return legal.Shown{Version: 1, At: t0}, nil
			}
			return legal.Shown{}, kernel.NotFound("no such page")
		}})
	must(t, err)
	send := func(name string) {
		t.Helper()
		errs := make([]error, atOnce)
		concurrently(atOnce, func(i int) {
			_, errs[i] = svc.Report(ctx, legal.ReportInput{URL: fmt.Sprintf("https://cadenza.example/s/%s-%d", name, i),
				Reason: legal.ReasonOther, Name: "A", Email: "a@example.com", Details: "d"})
		})
		for _, err := range errs {
			must(t, err)
		}
	}
	most := 0
	for i := range rounds {
		send(fmt.Sprintf("made-up-%d", i))
		n, err := repo.CountMissingReports(ctx, 2*mostMissing)
		must(t, err)
		most = max(most, n)
	}
	if most != mostMissing {
		t.Errorf("up to %d reports counted as about nothing, want %d", most, mostMissing)
	}
	later, all, after := 0, 0, legal.ReportCursor{}
	for {
		page, err := repo.ListReports(ctx, after, 500)
		must(t, err)
		for _, r := range page.Reports {
			all++
			if strings.HasPrefix(r.Path, "/s/later-") {
				later++
				if r.Shown.Version != 0 || r.Status != legal.ReportReceived {
					t.Fatalf("a report whose address shows something is listed as %+v", r)
				}
			}
		}
		if page.Next == nil {
			break
		}
		after = *page.Next
	}
	if later != shownLater || all != shownLater+mostMissing {
		t.Errorf("%d of %d reports whose address shows something are kept, %d in all, want %d", later, shownLater, all, shownLater+mostMissing)
	}
}
