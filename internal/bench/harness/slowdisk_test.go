package harness

import (
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// slowDisk is a server that, like the real one, writes one change at a time,
// on a disk that needs perWrite for each. A call that gives up while it waits
// for its turn fails, as over the network.
type slowDisk struct {
	next     http.Handler
	turn     chan struct{}
	perWrite time.Duration
}

func (d *slowDisk) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet && !strings.HasSuffix(r.URL.Path, "/wait") {
		select {
		case d.turn <- struct{}{}:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
		time.Sleep(d.perWrite)
		<-d.turn
	}
	return direct{d.next}.RoundTrip(r)
}

// On a disk slower than the expected load, the background mix must not pile up
// writes in front of the measured calls: a check that every action works then
// fails on a busy machine, whatever the server does.
func TestTheBackgroundLoadDoesNotPileUpOnASlowDisk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := worldOn(newQuestionServer())
		disk := &slowDisk{next: w.c.http.Transport.(direct).h, turn: make(chan struct{}, 1), perWrite: 2 * time.Second}
		w.c.http.Transport = disk
		o := smallOptions(t)
		o.Only = []string{"answer", "ask", "dismiss"}
		actions, _ := measure(t.Context(), w, o.selected(), nil, o)
		for _, a := range actions {
			if a.SetupError != "" || a.Errors > 0 || a.Latency.N != o.Samples {
				t.Errorf("%s: %d samples, %d errors (%s), setup: %s", a.Name, a.Latency.N, a.Errors, a.FirstError, a.SetupError)
			}
		}
	})
}
