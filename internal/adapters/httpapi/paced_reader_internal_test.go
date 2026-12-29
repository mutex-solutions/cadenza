package httpapi

import (
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// slowUpload sends each part of a body in a set time on a clock of its own.
type slowUpload struct {
	http.ResponseWriter
	clock    time.Time
	takes    time.Duration
	part     int
	deadline time.Time
}

func (u *slowUpload) SetReadDeadline(t time.Time) error {
	u.deadline = t
	return nil
}

func (u *slowUpload) Read(b []byte) (int, error) {
	u.clock = u.clock.Add(u.takes)
	return min(u.part, len(b)), nil
}

func (u *slowUpload) upload(declared int64) *importUpload {
	r := newImportUpload(u, u, declared)
	r.now = func() time.Time { return u.clock }
	r.ends = u.clock.Add(importTimeout(declared))
	return r
}

func readParts(t *testing.T, r io.Reader, times int) {
	t.Helper()
	buf := make([]byte, 1<<20)
	for range times {
		if _, err := r.Read(buf); err != nil {
			t.Fatal(err)
		}
	}
}

// Two slow uploads hold both places for hours when nobody else wants one, and
// give one up as soon as another account does. The one that lost its place
// reads that, and its release doesn't free the new one's.
func TestASlowImportGivesItsPlace(t *testing.T) {
	s := account.NewService(account.Deps{})
	a, b := &slowUpload{part: 60_000, takes: time.Second}, &slowUpload{part: 60_000, takes: time.Second}
	first, second := a.upload(maxImport), b.upload(maxImport)
	releaseFirst, err := s.StartImport("a", first)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartImport("b", second); err != nil {
		t.Fatal(err)
	}
	readParts(t, first, 5*3600)
	readParts(t, second, 10)
	if _, err := s.StartImport("c", nil); err != nil {
		t.Fatalf("a third account while a slow upload holds a place: %v", err)
	}
	if _, err := first.Read(make([]byte, 1)); !errors.Is(err, errGaveWay) || a.deadline.IsZero() {
		t.Fatalf("the slow upload went on: %v", err)
	}
	releaseFirst()
	if _, err := s.StartImport("d", nil); err == nil {
		t.Fatal("a third import runs at once")
	}
	readParts(t, second, 1)
}

// An upload keeps its place as long as it always did: until its size at 1 MB a
// second is over, unless it sends less than 32 KB a second.
func TestAnImportKeepsItsPlaceWhileItIsFast(t *testing.T) {
	for name, c := range map[string]struct {
		u        slowUpload
		declared int64
		parts    int
		gives    bool
	}{
		"just begun":              {slowUpload{part: 1, takes: time.Second}, maxImport, 50, false},
		"drips":                   {slowUpload{part: 1, takes: time.Second}, maxImport, 62, true},
		"steady":                  {slowUpload{part: pacedMinRate, takes: time.Second}, -1, 3000, false},
		"small, in its time":      {slowUpload{part: 60_000, takes: time.Second}, 1 << 20, 30, false},
		"small, past its time":    {slowUpload{part: 60_000, takes: time.Second}, 1 << 20, 32, true},
		"large, past its time":    {slowUpload{part: 1 << 19, takes: time.Second}, maxImport, 4200, true},
		"large, still in its own": {slowUpload{part: 1 << 19, takes: time.Second}, maxImport, 4000, false},
	} {
		r := c.u.upload(c.declared)
		readParts(t, r, c.parts)
		if got := r.GiveWay(); got != c.gives {
			t.Errorf("%s: gives way %v, want %v", name, got, c.gives)
		}
	}
}

// Waiting for bytes counts while it lasts, and an upload that is here stays.
func TestAnImportThatArrivedKeepsItsPlace(t *testing.T) {
	u := &slowUpload{}
	r := u.upload(maxImport)
	r.wait()
	u.clock = u.clock.Add(2 * time.Minute)
	r.now = func() time.Time { return u.clock }
	if err := r.arrived(0, io.EOF); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if r.GiveWay() {
		t.Fatal("it gave way although nothing was left to arrive")
	}
	waits := u.upload(maxImport)
	waits.wait()
	u.clock = u.clock.Add(2 * time.Minute)
	if !waits.GiveWay() {
		t.Fatal("a silent upload keeps its place")
	}
}
