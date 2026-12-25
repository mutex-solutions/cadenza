package legal

import (
	"context"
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
	list, err := s.List(ctx)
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

func TestALongSummaryIsCutBetweenLetters(t *testing.T) {
	var r Report
	r.keepShown(Shown{Summary: "a" + strings.Repeat("ế", maxShown)}, 0)
	if n := len(r.Shown.Summary); n > maxShown || n < maxShown-3 || !utf8.ValidString(r.Shown.Summary) {
		t.Fatalf("kept %d bytes, valid %v", n, utf8.ValidString(r.Shown.Summary))
	}
}
