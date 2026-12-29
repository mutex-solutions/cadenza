package legal

import (
	"context"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A report keeps what the page showed when it arrived: the page changes
// afterwards, the report doesn't.
func TestAReportKeepsWhatThePageShowed(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "")
	was := page
	t.Cleanup(func() { page = was })
	in := abuse()
	in.Version = 2
	if _, err := s.Report(ctx, in); err != nil {
		t.Fatal(err)
	}
	page = Shown{Title: "Harmless", Summary: "Nothing here", Version: 4, At: monday}
	list, err := s.List(ctx, ReportsQuery{})
	if err != nil {
		t.Fatal(err)
	}
	want := ShownPage{Title: "Prize", Summary: "Type your password", Version: 3, At: kernel.Millis(was.At), SeenVersion: 2}
	if got := list.Reports[0].Shown; got == nil || *got != want {
		t.Fatalf("shown = %+v, want %+v", got, want)
	}
}

func TestReportsFromBeforeSayNothingWasKept(t *testing.T) {
	if got := toSpec(Report{ID: "rp_old", CreatedAt: monday}); got.Shown != nil {
		t.Fatalf("shown = %+v", got.Shown)
	}
}

func TestOlderVersion(t *testing.T) {
	for _, c := range []struct{ seen, kept, want int }{{2, 3, 2}, {3, 3, 0}, {4, 3, 0}, {0, 3, 0}, {-1, 3, 0}} {
		if got := OlderVersion(c.seen, c.kept); got != c.want {
			t.Errorf("OlderVersion(%d, %d) = %d, want %d", c.seen, c.kept, got, c.want)
		}
	}
}

// The list has only the beginning of a long page and says so; the report
// alone has all of it. A page that just fits is not called cut.
func TestALongPageIsWholeInItsReport(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "")
	was := page
	t.Cleanup(func() { page = was })
	fits := strings.Repeat("ế", ListedText)
	for text, cut := range map[string]bool{fits: false, fits + " the last line": true} {
		page.Summary = text
		out, err := s.Report(ctx, abuse())
		if err != nil {
			t.Fatal(err)
		}
		list, err := s.List(ctx, ReportsQuery{})
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(list.Reports, func(r OperatorReport) bool { return r.ID == out.ID })
		if got := list.Reports[i].Shown; got.Summary != fits || got.Cut != cut {
			t.Errorf("listed %d bytes, cut %v; want %d, %v", len(got.Summary), got.Cut, len(fits), cut)
		}
		one, err := s.ViewAs(ctx, "o_admin", out.ID)
		if err != nil {
			t.Fatal(err)
		}
		if one.Shown.Summary != text || one.Shown.Cut {
			t.Errorf("the report has %d of %d bytes, cut %v", len(one.Shown.Summary), len(text), one.Shown.Cut)
		}
	}
}

// Opening one report must not tell a reported admin what the list hides.
func TestAReportedAdminOpensTheReportWithoutItsSender(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "")
	in := abuse()
	in.Signature = "Ana Example"
	out, err := s.Report(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	others := true
	s.d.PageOwner = func(context.Context, string) (kernel.OwnerID, error) { return "o_own", nil }
	s.d.OtherAdmin = func(context.Context, kernel.OwnerID) (bool, error) { return others, nil }
	view := func(admin kernel.OwnerID) OperatorReport {
		t.Helper()
		r, err := s.ViewAs(ctx, admin, out.ID)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := view("o_own"); !r.Own || r.Name+r.Email+r.Details+r.Signature != "" || r.Shown == nil {
		t.Errorf("the reported admin reads %+v", r)
	}
	if r := view("o_else"); r.Own || r.Email != in.Email || r.Details != in.Details {
		t.Errorf("another admin reads %+v", r)
	}
	if others = false; view("o_own").Email != in.Email {
		t.Error("the only admin can't read who sent it")
	}
}

// A counter-notice carries a name and a postal address. An admin whose own page
// it is about doesn't get it while another admin can decide.
func TestAnAdminDoesNotGetTheCounterNoticeAboutTheirPage(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "")
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Counter(ctx, out.ID, counter()); err != nil {
		t.Fatal(err)
	}
	others := true
	s.d.PageOwner = func(context.Context, string) (kernel.OwnerID, error) { return "o_own", nil }
	s.d.OtherAdmin = func(context.Context, kernel.OwnerID) (bool, error) { return others, nil }
	read := func(who string, admin kernel.OwnerID, want bool) {
		t.Helper()
		list, err := s.ListAs(ctx, admin, ReportsQuery{})
		if err != nil {
			t.Fatal(err)
		}
		one, err := s.ViewAs(ctx, admin, out.ID)
		if err != nil {
			t.Fatal(err)
		}
		for where, r := range map[string]OperatorReport{"list": list.Reports[0], "report": one} {
			if (r.Counter != nil) != want || r.Status != ReportCountered {
				t.Errorf("%s, %s: %s with counter-notice %+v, want one: %v", who, where, r.Status, r.Counter, want)
			}
		}
	}
	read("the page's admin", "o_own", false)
	read("another admin", "o_else", true)
	others = false
	read("the only admin", "o_own", true)
}

func TestALongSummaryIsCutBetweenLetters(t *testing.T) {
	var r Report
	r.keepShown(Shown{Summary: "a" + strings.Repeat("ế", maxShown)}, 0)
	if n := len(r.Shown.Summary); n > maxShown || n < maxShown-3 || !utf8.ValidString(r.Shown.Summary) {
		t.Fatalf("kept %d bytes, valid %v", n, utf8.ValidString(r.Shown.Summary))
	}
	r.keepShown(Shown{Summary: "a" + strings.Repeat("🇻🇳", maxShown/8)}, 0)
	if n := len(r.Shown.Summary); n != maxShown-7 {
		t.Fatalf("kept %d bytes of flags, want whole ones", n)
	}
}
