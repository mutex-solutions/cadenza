package requestgroup

import "testing"

func TestPanicCancelsAndJoinsSiblings(t *testing.T) {
	stop := make(chan struct{})
	g := Group{Cancel: func() { close(stop) }}
	joined := false
	g.Go(func() { <-stop; joined = true; panic("second") })
	g.Go(func() { panic("first") })
	defer func() {
		if v := recover(); v != "first" || !joined {
			t.Fatalf("panic %v, sibling joined: %v", v, joined)
		}
	}()
	g.Wait()
}
