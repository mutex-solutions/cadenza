package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Nor does a person whose own account is suspended see it.
func testSuspendedReader(t *testing.T, s Store, id string, want func(string, int)) {
	t.Helper()
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: owner, Role: account.RoleMember, CreatedAt: fixtureNow}))
	want("the person has an account", 1)
	_, err := s.Account().SetSuspended(ctx, owner, &fixtureNow)
	must(t, err)
	want("the person is suspended", 0)
	if _, err := s.Sharing().GetOpenRecipient(ctx, id, owner); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("a suspended person's copy: %v", err)
	}
	_, err = s.Account().SetSuspended(ctx, owner, nil)
	must(t, err)
	want("the person's suspension ended", 1)
	if _, err := s.Sharing().GetOpenRecipient(ctx, id, owner); err != nil {
		t.Errorf("once it ended: %v", err)
	}
}

// A copy an admin took down, or whose sender is suspended, is in no list,
// search or count of the person it was sent to, for as long as that lasts. A
// report nobody decided, or about one file of the copy, hides nothing.
func testHiddenShares(t *testing.T, s Store) {
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: "o_sender", Role: account.RoleMember, CreatedAt: fixtureNow}))
	id := addSharedCopy(t, s, sharedCopySpec{id: "c_down", title: "Phishing", delivery: sharingdomain.Accept, at: fixtureNow})
	want := func(when string, n int) {
		t.Helper()
		if got := len(sharedPage(t, s, library.Filter{Who: librarydomain.WhoShared})); got != n {
			t.Errorf("%s: the library lists %d, want %d", when, got, n)
		}
		if got := len(sharedPage(t, s, library.Filter{Words: library.SearchWords("phishing")})); got != n {
			t.Errorf("%s: search finds %d, want %d", when, got, n)
		}
		counts, err := s.Library().LibraryCounts(ctx, owner, library.Filter{})
		must(t, err)
		total := 0
		for _, c := range counts {
			total += c.Total
		}
		if total != n {
			t.Errorf("%s: the library counts %d, want %d", when, total, n)
		}
		rows, err := s.Sharing().ListShared(ctx, owner, "", nil, 10)
		must(t, err)
		if len(rows) != n {
			t.Errorf("%s: Shared with you lists %d, want %d", when, len(rows), n)
		}
	}
	report := func(path string) *legal.Report {
		t.Helper()
		r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonPhishing, Path: path, Name: "Bao", Email: "bao@example.com",
			Details: "asks for passwords", Status: legal.ReportReceived, CreatedAt: fixtureNow}
		must(t, s.Legal().CreateReport(ctx, r))
		return r
	}
	set := func(r *legal.Report, status string) {
		t.Helper()
		from := r.Status
		r.Status, r.DecidedAt = status, fixtureNow
		must(t, s.Legal().UpdateReport(ctx, r, from))
	}
	set(report("/s/slug-"+id+"/files/abc"), legal.ReportDisabled)
	r := report("/s/slug-" + id)
	want("reported", 1)
	for _, status := range []string{legal.ReportDisabled, legal.ReportCountered, legal.ReportUpheld} {
		set(r, status)
		want(status, 0)
	}
	set(r, legal.ReportRestored)
	want("restored", 1)

	_, err := s.Account().SetSuspended(ctx, "o_sender", &fixtureNow)
	must(t, err)
	want("sender suspended", 0)
	_, err = s.Account().SetSuspended(ctx, "o_sender", nil)
	must(t, err)
	want("suspension ended", 1)
	testSuspendedReader(t, s, id, want)

	// While the copy to show is down, another of the same original is shown.
	for _, c := range []sharedCopySpec{{id: "c_first", version: 3}, {id: "c_second", version: 2}} {
		c.title, c.original, c.delivery, c.at = "Phishing "+c.id, "t_twice", sharingdomain.Accept, fixtureNow
		addSharedCopy(t, s, c)
	}
	shows := func(when, title string) {
		t.Helper()
		if rows := sharedPage(t, s, library.Filter{Words: library.SearchWords("c_")}); len(rows) != 1 || rows[0].Title != title {
			t.Errorf("%s: %+v, want only %q", when, rows, title)
		}
	}
	shows("two copies of one original", "Phishing c_first")
	set(report("/s/slug-c_first"), legal.ReportDisabled)
	shows("the first taken down", "Phishing c_second")
}
