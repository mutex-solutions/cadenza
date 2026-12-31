package storetest

import (
	"slices"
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
	checkCounterLink(t, repo, r.ID)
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

// checkCounterLink stores the links to a report's counter-notice: a new one
// takes the place of the one before, which still finds its report.
func checkCounterLink(t *testing.T, repo legal.Repo, id string) {
	t.Helper()
	reads := func(sent, shown bool) {
		t.Helper()
		one, err := repo.GetReport(ctx, id)
		must(t, err)
		page, err := repo.ListReports(ctx, legal.ReportCursor{}, 500)
		must(t, err)
		i := slices.IndexFunc(page.Reports, func(r legal.Report) bool { return r.ID == id })
		is := func(c *legal.Counter) bool { return c.PassedOn == sent && c.SenderShown == shown }
		if i < 0 || !is(one.Counter) || !is(page.Reports[i].Counter) {
			t.Fatalf("counter = %+v, in the list %+v; want sent %v, sender shown %v", one.Counter, page.Reports, sent, shown)
		}
	}
	finds := func(hash string, want bool) {
		t.Helper()
		if report, current, err := repo.CounterLinkReport(ctx, hash); err != nil || report != id || current != want {
			t.Fatalf("link %s = %q, %v, %v; want current %v", hash, report, current, err, want)
		}
	}
	save := func(l legal.CounterLink) {
		t.Helper()
		must(t, repo.SaveCounterLink(ctx, id, l))
		reads(l.Sent, l.SenderShown)
	}
	reads(false, false) // from before there were links
	save(legal.CounterLink{Hash: "first"})
	finds("first", true)
	save(legal.CounterLink{Hash: "first", Sent: true})
	finds("first", true)
	save(legal.CounterLink{Hash: "second", SenderShown: true})
	finds("first", false)
	finds("second", true)
	save(legal.CounterLink{Hash: "second", Sent: true, SenderShown: true})
	finds("second", true)
	save(legal.CounterLink{})
	finds("second", false)
	for _, wrong := range []string{"", "third", id} {
		if _, _, err := repo.CounterLinkReport(ctx, wrong); !kernel.Is(err, kernel.KindNotFound) {
			t.Fatalf("link %q: %v", wrong, err)
		}
	}
}

// testReportList pages through the reports: undecided legal notices first,
// however old, then the other undecided ones, then counter-notices, then what
// else is down, then the decided, each newest first; the totals cover every page.
func testReportList(t *testing.T, s Store) {
	repo := s.Legal()
	if page, err := repo.ListReports(ctx, legal.ReportCursor{}, 2); err != nil || len(page.Reports)+page.Pending+page.Decided != 0 || page.Next != nil {
		t.Fatalf("no reports: %+v, %v", page, err)
	}
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	add := func(minute int, status, reason string) string {
		r := &legal.Report{ID: kernel.NewID("rp"), Reason: reason, Path: "/p/x", Name: "A", Email: "a@example.com",
			Details: "d", Status: status, CreatedAt: at.Add(time.Duration(minute) * time.Minute)}
		must(t, repo.CreateReport(ctx, r))
		return r.ID
	}
	const other, notice = legal.ReasonOther, legal.ReasonCopyright
	copied, illegal := add(-2, legal.ReportReceived, notice), add(-1, legal.ReportReceived, legal.ReasonIllegal)
	oldest := add(0, legal.ReportReceived, legal.ReasonMalware)
	twins := []string{add(1, legal.ReportReceived, other), add(1, legal.ReportReceived, legal.ReasonPhishing)} // in the same millisecond
	slices.Sort(twins)
	// Once it is decided, a notice has no place of its own.
	down, countered := add(2, legal.ReportDisabled, notice), add(3, legal.ReportCountered, other)
	rejected, upheld, restored := add(4, legal.ReportRejected, notice), add(5, legal.ReportUpheld, other), add(6, legal.ReportRestored, other)
	want := []string{illegal, copied, twins[1], twins[0], oldest, countered, down, restored, upheld, rejected}
	for _, size := range []int{1, 2, 3, len(want), 500} {
		var got []string
		var after legal.ReportCursor
		for {
			page, err := repo.ListReports(ctx, after, size)
			must(t, err)
			if len(page.Reports) > size || page.Pending != 7 || page.Decided != 3 {
				t.Fatalf("a page of %d has %d reports, %d pending, %d decided", size, len(page.Reports), page.Pending, page.Decided)
			}
			for _, r := range page.Reports {
				got = append(got, r.ID)
			}
			if page.Next == nil {
				break
			}
			after = *page.Next
		}
		if !slices.Equal(got, want) {
			t.Fatalf("in pages of %d: %v, want %v", size, got, want)
		}
	}
}

// ReportIndexes are the queries a new report starts with and the index each
// has to use on both engines.
var ReportIndexes = map[string]string{
	"OpenReportsOf": "reports_open_page", "CountOpenNotices": "reports_open_page", "MissingReports": "reports_open_missing",
	"CountMissingReports": "reports_open_missing", "MissingReportsAfter": "reports_open_missing", "ReportWithText": "reports_with_text",
}

// testReportsOfLongAddresses tells apart the reports about pages whose made-up
// addresses start the same and are longer than an index takes.
func testReportsOfLongAddresses(t *testing.T, s Store) {
	repo := s.Legal()
	var long strings.Builder
	long.WriteString("/s/")
	for i := range 700 { // letters that don't compress to an index's size
		long.WriteRune(rune(0x4e00 + i*i%20_000))
	}
	want := map[string]string{}
	for _, end := range []string{"a", "b"} {
		page := long.String() + end
		r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonCopyright, Path: page + "/files/x", Name: "A", Email: "a@example.com",
			Details: "d", Status: legal.ReportReceived, CreatedAt: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)}
		must(t, repo.CreateReport(ctx, r))
		want[page] = r.ID
	}
	for page, id := range want {
		if got, err := repo.OpenReportsOf(ctx, page, 5); err != nil || !slices.Equal(got, []string{id}) {
			t.Errorf("a long page has the reports %v, %v; want %s", got, err, id)
		}
		if n, err := repo.CountOpenNotices(ctx, page); err != nil || n != 1 {
			t.Errorf("a long page has %d notices, %v", n, err)
		}
	}
}

// testOpenReports finds the undecided reports about a page and its files, and
// counts further ones on one of them until it is decided.
func testOpenReports(t *testing.T, s Store) {
	repo := s.Legal()
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	add := func(minute int, path, status string) *legal.Report {
		r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: path, Name: "A", Email: "a@example.com",
			Details: "d", Status: status, CreatedAt: at.Add(time.Duration(minute) * time.Minute)}
		must(t, repo.CreateReport(ctx, r))
		return r
	}
	page, file := add(0, "/p/a_b", legal.ReportReceived), add(1, "/p/a_b/files/x", legal.ReportReceived)
	add(2, "/p/a_b", legal.ReportRejected)
	add(3, "/p/a_bc", legal.ReportReceived)
	add(4, "/p/axb", legal.ReportReceived)
	for limit, want := range map[int][]string{5: {file.ID, page.ID}, 1: {file.ID}} {
		if got, err := repo.OpenReportsOf(ctx, "/p/a_b", limit); err != nil || !slices.Equal(got, want) {
			t.Fatalf("at most %d open: %v, %v; want %v", limit, got, err, want)
		}
	}
	for range 11 {
		if ok, err := repo.CountOnReport(ctx, file.ID); !ok || err != nil {
			t.Fatalf("counting: %v, %v", ok, err)
		}
	}
	got, err := repo.GetReport(ctx, file.ID)
	if err != nil || got.More != 11 || got.Note != "" {
		t.Fatalf("counted %d, note %q, %v", got.More, got.Note, err)
	}
	got.Status, got.Note, got.DecidedAt = legal.ReportRejected, "7", at
	must(t, repo.UpdateReport(ctx, got, legal.ReportReceived))
	if ok, err := repo.CountOnReport(ctx, file.ID); ok || err != nil {
		t.Fatalf("counting on a decided report: %v, %v", ok, err)
	}
	if got, err = repo.GetReport(ctx, file.ID); err != nil || got.More != 0 || got.Note != "7" {
		t.Fatalf("decided: %d more, note %q, %v", got.More, got.Note, err)
	}
}

// testOpenNotices counts the undecided legal notices about a page and its
// files, for just the reasons legal.IsNotice names.
func testOpenNotices(t *testing.T, s Store) {
	repo := s.Legal()
	add := func(reason, path, status string) {
		must(t, repo.CreateReport(ctx, &legal.Report{ID: kernel.NewID("rp"), Reason: reason, Path: path, Name: "A", Email: "a@example.com",
			Details: "d", Status: status, CreatedAt: time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)}))
	}
	want := 0
	for _, reason := range []string{legal.ReasonCopyright, legal.ReasonMalware, legal.ReasonPhishing, legal.ReasonIllegal, legal.ReasonHarassment, legal.ReasonOther} {
		add(reason, "/p/a_b", legal.ReportReceived)
		add(reason, "/p/a_b/files/x", legal.ReportReceived)
		add(reason, "/p/a_b", legal.ReportRejected)
		add(reason, "/p/a_bc", legal.ReportReceived)
		add(reason, "/p/axb", legal.ReportReceived)
		if legal.IsNotice(reason) {
			want += 2
		}
		if got, err := repo.CountOpenNotices(ctx, "/p/a_b"); err != nil || got != want {
			t.Fatalf("with %s: %d open notices, %v; want %d", reason, got, err, want)
		}
	}
}

// testMissingReports lists and drops only the undecided reports about private
// links that showed nothing, legal notices last, each oldest first.
func testMissingReports(t *testing.T, s Store) {
	repo := s.Legal()
	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	add := func(path, reason, status string, shown legal.Shown) string {
		at = at.Add(time.Second)
		r := &legal.Report{ID: kernel.NewID("rp"), Reason: reason, Path: path, Name: "A", Email: "a@example.com",
			Details: "d", Status: status, CreatedAt: at, Shown: shown}
		must(t, repo.CreateReport(ctx, r))
		return r.ID
	}
	notice := add("/s/a", legal.ReasonCopyright, legal.ReportReceived, legal.Shown{})
	first := add("/s/b/files/x", legal.ReasonOther, legal.ReportReceived, legal.Shown{})
	others := []string{
		add("/s/c", legal.ReasonOther, legal.ReportReceived, legal.Shown{Version: 1, At: at}),
		add("/s/l/d", legal.ReasonOther, legal.ReportReceived, legal.Shown{At: at}),
		add("/p/e", legal.ReasonOther, legal.ReportReceived, legal.Shown{}),
		add("/s/f", legal.ReasonOther, legal.ReportRejected, legal.Shown{}),
	}
	second := add("/s/g", legal.ReasonIllegal, legal.ReportReceived, legal.Shown{})
	got, err := repo.MissingReports(ctx, 10)
	must(t, err)
	if len(got) != 3 || got[0].ID != first || got[1].ID != notice || got[2].ID != second ||
		got[0].Path != "/s/b/files/x" || got[0].Reason != legal.ReasonOther || got[0].CreatedAt.IsZero() {
		t.Fatalf("listed %+v", got)
	}
	if got, err = repo.MissingReports(ctx, 1); err != nil || len(got) != 1 || got[0].ID != first {
		t.Fatalf("the first of them: %+v, %v", got, err)
	}
	drop := func(id string, want bool) {
		t.Helper()
		if ok, err := repo.DropMissingReport(ctx, id); err != nil || ok != want {
			t.Fatalf("dropped %s: %v, %v; want %v", id, ok, err, want)
		}
	}
	for _, id := range others {
		drop(id, false)
		_, err := repo.GetReport(ctx, id)
		must(t, err)
	}
	drop(first, true)
	drop(first, false)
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
	page, err := repo.ListReports(ctx, legal.ReportCursor{}, 5)
	must(t, err)
	list := page.Reports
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
