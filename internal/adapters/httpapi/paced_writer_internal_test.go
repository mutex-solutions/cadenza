package httpapi

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

// slowClient takes each write in a set time on a clock of its own, and notes
// how long the server was ready to wait for it.
type slowClient struct {
	http.ResponseWriter
	clock  time.Time
	takes  time.Duration
	allows time.Duration
}

func (c *slowClient) SetWriteDeadline(t time.Time) error {
	c.allows = time.Until(t).Round(time.Second)
	return nil
}

func (c *slowClient) Write(b []byte) (int, error) {
	c.clock = c.clock.Add(c.takes)
	return len(b), nil
}

func (c *slowClient) reads(size, times int) (int, error) {
	w := newPacedWriter(c)
	w.now = func() time.Time { return c.clock }
	for i := range times {
		if _, err := w.Write(make([]byte, size)); err != nil {
			return i, err
		}
	}
	return times, nil
}

// A client that takes nothing is given up after pacedStall, however much it
// has read before.
func TestADownloadWaitsOnlySoLongForOneWrite(t *testing.T) {
	c := &slowClient{}
	if _, err := c.reads(1<<20, 100); err != nil || c.allows != pacedStall {
		t.Fatalf("a write may take %v (%v), want %v", c.allows, err, pacedStall)
	}
}

// A client that keeps taking a little at a time is given up too; one at a
// usable speed gets all of a long download.
func TestADownloadEndsForAClientThatDrips(t *testing.T) {
	drip := &slowClient{takes: 10 * time.Second}
	if n, err := drip.reads(4<<10, 1000); !errors.Is(err, errReadsTooSlowly) || n > 7 {
		t.Fatalf("the drip got %d writes, then %v", n, err)
	}
	slow := &slowClient{takes: time.Second}
	if n, err := slow.reads(pacedMinRate, 10_000); err != nil {
		t.Fatalf("a slow but steady client got %d writes, then %v", n, err)
	}
}
