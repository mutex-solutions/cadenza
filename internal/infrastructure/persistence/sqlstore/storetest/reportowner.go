package storetest

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// A report remembers who owned the page even if the page was off line and
// later goes away. An unknown address has no owner to remember.
func testReportOwner(t *testing.T, s Store) {
	for _, slug := range []string{"online", "offline", "unknown"} {
		t.Run(slug, func(t *testing.T) {
			gone := false
			svc, err := legal.NewService(ctx, legal.Deps{Store: s.Legal(), Clock: kernel.NewFakeClock(time.Unix(42, 0)), Log: slog.New(slog.DiscardHandler), Hosts: []string{"example.org"},
				CheckTarget: func(context.Context, string) (legal.Shown, error) {
					if slug != "online" {
						return legal.Shown{}, kernel.NotFound("no page")
					}
					return legal.Shown{At: time.Unix(40, 0)}, nil
				},
				PageOwner: func(context.Context, string) (kernel.OwnerID, error) {
					if gone || slug == "unknown" {
						return "", kernel.NotFound("no page")
					}
					return "ana", nil
				},
				OtherAdmin: func(context.Context, kernel.OwnerID) (bool, error) { return true, nil }})
			must(t, err)
			rep, err := svc.Report(ctx, legal.ReportInput{URL: "https://example.org/s/" + slug, Reason: legal.ReasonPhishing, Name: "Bao", Email: "bao@example.org", Details: "wrong page"})
			must(t, err)
			gone = true
			want := slug != "unknown"
			view, err := svc.ViewAs(ctx, "ana", rep.ID)
			must(t, err)
			if view.Own != want {
				t.Errorf("own in view: %t, want %t", view.Own, want)
			}
			list, err := svc.ListAs(ctx, "ana", legal.ReportsQuery{})
			must(t, err)
			for _, r := range list.Reports {
				if r.ID == rep.ID && r.Own != want {
					t.Errorf("own in list: %t, want %t", r.Own, want)
				}
			}
			_, err = svc.DecideAs(ctx, "ana", rep.ID, legal.DecideReportInput{Action: legal.ActionReject})
			if want && !kernel.Is(err, kernel.KindForbidden) || !want && err != nil {
				t.Errorf("decision: %v", err)
			}
		})
	}
}

func reportTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"Reports":                testReports,
		"ReportOwner":            testReportOwner,
		"OpenReports":            testOpenReports,
		"OpenNotices":            testOpenNotices,
		"MissingReports":         testMissingReports,
		"MissingReportsAtOnce":   testMissingReportsAtOnce,
		"MissingReportsInTurn":   testMissingReportsInTurn,
		"ReportShows":            testReportShows,
		"ReportsOfLongAddresses": testReportsOfLongAddresses,
		"ReportList":             testReportList,
		"LongReport":             testLongReport,
	}
}
