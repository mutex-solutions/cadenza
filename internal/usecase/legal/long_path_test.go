package legal

import (
	"context"
	"strings"
	"testing"
	"time"
)

// What lies under a path of a megabyte is not looked up part by part, which
// takes minutes.
func TestALongPathIsLookedUpAtOnce(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newService(t, "")
	out, err := s.Report(ctx, abuse())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(ctx, out.ID, DecideReportInput{Action: ActionDisable}); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("/a", 500_000)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for p, want := range map[string]bool{"/p/abc" + long: true, "/p/abc//" + long: true, "/p/abcd" + long: false, "/p/ab" + long: false, long: false} {
			if _, down := s.Disabled(p); down != want {
				t.Errorf("%.10s…: down %v, want %v", p, down, want)
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("still looking after 20 s")
	}
}
