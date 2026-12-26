package notify

import (
	"context"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Renames refresh the library but never send a push. Each group of 50
// recipients represents a separate shared artifact.
func TestRenamesNeedNoPushWorkers(t *testing.T) {
	for _, n := range []int{1, 50, 500} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			d := &dispatcher{s: NewService(Deps{}), queues: map[kernel.OwnerID]chan eventlogdomain.Event{}}
			defer d.wg.Wait()
			defer cancel()
			for i := range n {
				d.route(ctx, eventlogdomain.Event{Owner: kernel.OwnerID(fmt.Sprintf("o_%d", i)), ThreadID: fmt.Sprintf("t_%d", i/50), Kind: eventlogdomain.EventArtifactRenamed, Seq: int64(i + 1)})
			}
			d.mu.Lock()
			workers := len(d.queues)
			d.mu.Unlock()
			if workers != 0 {
				t.Errorf("%d push queues for %d rename events", workers, n)
			}
		})
	}
}
