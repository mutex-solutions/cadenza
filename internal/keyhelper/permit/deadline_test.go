package permit

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
)

// Between two times that carry Go's own clock, Sub doesn't see that the day was
// set. No test can set the day, so this looks at what is kept.
func TestDeadlineIsKeptByTheDayAlone(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()
	now := time.Now()
	if !strings.Contains(now.String(), " m=") {
		t.Fatal("the time carries no clock of Go: this test shows nothing")
	}
	g := &keyhelper.Grant{ID: "kr_1", Asked: now, Deadline: now.Add(time.Minute), Use: &keytest.Use{}}
	p := Watch(ctx, &keytest.Relay{}, g, keytest.NewClock(now)).(*permit)
	if strings.Contains(p.deadline.String(), " m=") || !p.deadline.Equal(g.Deadline) {
		t.Errorf("kept as %s", p.deadline)
	}
}
