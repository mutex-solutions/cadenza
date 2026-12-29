package sharingdomain

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestAPageOpensUntilItsEndWhileItIsOn(t *testing.T) {
	now := time.UnixMilli(1_000_000).UTC()
	var p Page
	if p.Shut(now.Add(100 * 365 * 24 * time.Hour)) {
		t.Fatal("a page from before pages had an end is shut")
	}
	end := now.Add(time.Hour).UnixMilli()
	if err := p.Set(PageChange{EndsAt: &end}, now); err != nil {
		t.Fatal(err)
	}
	if p.Shut(now.Add(time.Hour-time.Millisecond)) || !p.Shut(now.Add(time.Hour)) {
		t.Error("it must open until its end and not at it")
	}
	later := now.Add(2 * time.Hour)
	if err := p.Set(PageChange{On: new(false), EndsAt: &end}, later); err != nil {
		t.Fatalf("the end it has, sent again after it passed: %v", err)
	}
	if err := p.Set(PageChange{On: new(false)}, later.Add(time.Hour)); err != nil || !p.OffAt.Equal(later) {
		t.Errorf("switched off twice: %v, off since %v", err, p.OffAt)
	}
	if err := p.Set(PageChange{On: new(true), EndsAt: new(int64(0))}, later); err != nil || p != (Page{}) {
		t.Errorf("on again for ever: %v, %+v", err, p)
	}
}

func TestAPagesEndLiesAhead(t *testing.T) {
	now := time.UnixMilli(1_000_000).UTC()
	for _, end := range []int64{-1, 1, now.UnixMilli(), now.Add(11 * 365 * 24 * time.Hour).UnixMilli(), 1 << 62} {
		var p Page
		if err := p.Set(PageChange{EndsAt: &end}, now); !kernel.Is(err, kernel.KindInvalid) || p != (Page{}) {
			t.Errorf("end %d: %v, %+v", end, err, p)
		}
	}
}

func TestAPagesEndIsCountedInDaysByTheServer(t *testing.T) {
	now := time.UnixMilli(1_000_000).UTC()
	wrong := now.Add(-24 * time.Hour).UnixMilli() // what a device a day behind makes of "1 day"
	p := Page{}
	if err := p.Set(PageChange{EndsAt: &wrong, EndsInDays: new(1)}, now); err != nil || !p.EndsAt.Equal(now.Add(24*time.Hour)) {
		t.Errorf("one day: %v, ends %v", err, p.EndsAt)
	}
	if err := p.Set(PageChange{EndsInDays: new(0)}, now); err != nil || p != (Page{}) {
		t.Errorf("never: %v, %+v", err, p)
	}
	for _, days := range []int{-1, 3651, 1 << 60, -1 << 60} {
		if err := p.Set(PageChange{EndsInDays: &days}, now); !kernel.Is(err, kernel.KindInvalid) || p != (Page{}) {
			t.Errorf("%d days: %v, %+v", days, err, p)
		}
	}
}
