package httpapi

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// slowUpload sends each part of a body in a set time on a clock of its own,
// and notes how long the server was ready to wait for it.
type slowUpload struct {
	http.ResponseWriter
	clock  time.Time
	takes  time.Duration
	part   int
	allows time.Duration
}

func (u *slowUpload) SetReadDeadline(t time.Time) error {
	u.allows = t.Sub(u.clock)
	return nil
}

func (u *slowUpload) Read(b []byte) (int, error) {
	u.clock = u.clock.Add(u.takes)
	return min(u.part, len(b)), nil
}

// sends reads the body until it ends or times parts have arrived.
func (u *slowUpload) sends(declared int64, times int) (int, error) {
	r := newPacedReader(u, u, declared)
	r.now = func() time.Time { return u.clock }
	r.ends = u.clock.Add(importTimeout(declared))
	buf := make([]byte, 1<<20)
	for i := range times {
		if _, err := r.Read(buf); err != nil {
			return i, err
		}
	}
	return times, nil
}

// An upload that sends nothing is given up after pacedStall, whatever size it
// declares, and one that drips ends soon after.
func TestAnUploadWaitsOnlySoLongForItsClient(t *testing.T) {
	for _, declared := range []int64{-1, maxImport} {
		u := &slowUpload{part: 1 << 20}
		if _, err := u.sends(declared, 100); err != nil || u.allows != pacedStall {
			t.Errorf("declared %d: a part may take %v (%v), want %v", declared, u.allows, err, pacedStall)
		}
		drip := &slowUpload{part: 1, takes: 10 * time.Second}
		if n, err := drip.sends(declared, 1000); !errors.Is(err, errSendsTooSlowly) || n > 7 {
			t.Errorf("declared %d: the drip sent %d parts, then %v", declared, n, err)
		}
	}
	slow := &slowUpload{part: pacedMinRate, takes: time.Second}
	if n, err := slow.sends(-1, 3000); err != nil {
		t.Errorf("a slow but steady upload sent %d parts, then %v", n, err)
	}
	small := &slowUpload{part: 1 << 10}
	if _, err := small.sends(1<<20, 1); err != nil || small.allows != importTimeout(1<<20) {
		t.Errorf("a small upload has %v (%v), want %v in all", small.allows, err, importTimeout(1<<20))
	}
}

// Once the whole upload is here no deadline is left to pass while the server
// imports it.
func TestAReceivedUploadLeavesNoDeadline(t *testing.T) {
	w := &deadlineRecorder{}
	if _, err := io.ReadAll(newPacedReader(w, strings.NewReader("x"), 1)); err != nil || !w.deadline.IsZero() {
		t.Fatalf("deadline = %v, %v", w.deadline, err)
	}
}

// Without a way to set deadlines (a test recorder) an upload is read all the same.
func TestAnUploadIsReadWithoutDeadlines(t *testing.T) {
	r := newPacedReader(httptest.NewRecorder(), io.LimitReader(&slowUpload{part: 10}, 30), 30)
	if b, err := io.ReadAll(r); err != nil || len(b) != 30 {
		t.Fatalf("%d bytes, %v", len(b), err)
	}
}
