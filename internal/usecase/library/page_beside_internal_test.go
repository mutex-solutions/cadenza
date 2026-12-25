package library

import (
	"context"
	"errors"
	"testing"
)

// What a read beside the caller's ends with reaches the caller: its result,
// its error, or its panic, which must fail one request and not the server.
func TestBesideGivesTheCallerTheEnd(t *testing.T) {
	failed := errors.New("failed")
	wait, stop := beside(t.Context(), func(context.Context) (int, error) { return 7, failed })
	defer stop()
	if n, err := wait(); n != 7 || !errors.Is(err, failed) {
		t.Errorf("got %d, %v", n, err)
	}

	wait, stop = beside(t.Context(), func(context.Context) (int, error) { panic("broken") })
	defer stop()
	defer func() {
		if p := recover(); p != "broken" {
			t.Errorf("the caller got the panic %v", p)
		}
	}()
	_, _ = wait()
	t.Error("a panic was lost")
}

// A caller that leaves early leaves no read behind.
func TestBesideStops(t *testing.T) {
	ended := false
	_, stop := beside(t.Context(), func(ctx context.Context) (int, error) {
		<-ctx.Done()
		ended = true
		return 0, ctx.Err()
	})
	stop()
	if !ended {
		t.Error("stop returned before the read ended")
	}
}

// The counts take the number of received copies from the page, once it is
// read, and don't wait for a page that never comes.
func TestReceivedCountWaitsForThePage(t *testing.T) {
	read := make(chan struct{})
	r := &ReceivedCount{PageRead: read}
	wait, stop := beside(t.Context(), func(ctx context.Context) (ReceivedCount, error) {
		n, known, err := r.Wait(ctx)
		if !known {
			t.Error("the page's count is not known")
		}
		return n, err
	})
	defer stop()
	r.Total, r.Matching, r.Known = 5, 2, true
	close(read)
	if n, err := wait(); err != nil || n.Total != 5 || n.Matching != 2 {
		t.Errorf("got %+v, %v", n, err)
	}

	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, known, err := (&ReceivedCount{PageRead: make(chan struct{})}).Wait(gone); known || !errors.Is(err, context.Canceled) {
		t.Errorf("a request that ended: known %v, %v", known, err)
	}
	var none *ReceivedCount
	if _, known, err := none.Wait(t.Context()); known || err != nil {
		t.Errorf("no page to ask: known %v, %v", known, err)
	}
}
