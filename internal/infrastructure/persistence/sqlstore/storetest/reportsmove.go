package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// testReportsMove: the reports about a page and its files name its new
// address, decided or not; another page's stay, also when its address only
// begins like it.
func testReportsMove(t *testing.T, s Store) {
	repo := s.Legal()
	want := map[string]string{}
	for path, to := range map[string]string{
		"/p/abc": "/p/new", "/p/abc/files/f1": "/p/new/files/f1",
		"/p/abcd": "/p/abcd", "/p/abcd/files/f1": "/p/abcd/files/f1", "/s/abc": "/s/abc", "/p/aXc": "/p/aXc",
	} {
		for _, status := range []string{legal.ReportReceived, legal.ReportRejected} {
			r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: path, Status: status, CreatedAt: t0}
			must(t, repo.CreateReport(ctx, r))
			want[r.ID] = to
		}
	}
	must(t, s.Sharing().MoveReports(ctx, "/p/abc", "/p/new"))
	for id, path := range want {
		if r, err := repo.GetReport(ctx, id); err != nil || r.Path != path {
			t.Errorf("report = %+v, %v; want %s", r, err, path)
		}
	}
}
