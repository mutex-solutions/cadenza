package legal

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestReportCursorReadsBack(t *testing.T) {
	want := ReportCursor{Place: 3, CreatedAt: 1797249600123, ID: kernel.NewID("rp")}
	if got, err := parseReportCursor(want.String()); err != nil || got != want {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestListRefusesABadCursorOrLimit(t *testing.T) {
	s, _, _ := newService(t, "")
	for _, q := range []ReportsQuery{{Cursor: "?"}, {Cursor: "bm9wZQ"}, {Limit: -1}, {Limit: maxListed + 1}} {
		if _, err := s.List(context.Background(), q); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%+v: %v", q, err)
		}
	}
}
