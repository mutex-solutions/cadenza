package notify

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// turns are the posts one owner's worker leaves unclaimed until their grace
// ends, so that they are described against current state. It never sleeps in
// front of a question.
type turns struct {
	d       *dispatcher
	pending []eventlogdomain.Event
	due     <-chan time.Time // when the first of them has its turn
}

// take handles e, or leaves it for later when it is a post in its grace.
func (t *turns) take(ctx context.Context, e eventlogdomain.Event) {
	if e.Kind == eventlogdomain.EventPostAdded && len(t.pending) < ownerQueue && t.d.s.clock.Now().Sub(e.At) < library.PostGrace {
		t.pending = append(t.pending, e)
		return
	}
	t.handle(ctx, e)
}

// handle handles e after the posts of its artifact that a slow send left
// waiting past their grace: the pause between two notifications would
// otherwise keep the earlier one silent. False when the server stops before
// e's turn.
func (t *turns) handle(ctx context.Context, e eventlogdomain.Event) bool {
	for i := 0; i < len(t.pending); {
		p := t.pending[i]
		if p.ThreadID != e.ThreadID || p.Seq >= e.Seq || t.d.s.clock.Now().Sub(p.At) < library.PostGrace {
			i++
			continue
		}
		t.handlePending(ctx, i)
		if ctx.Err() != nil {
			return false
		}
	}
	t.d.handle(ctx, e)
	t.d.handled(e)
	return true
}

func (t *turns) handlePending(ctx context.Context, i int) {
	p := t.pending[i]
	t.pending, t.due = slices.Delete(t.pending, i, i+1), nil
	t.d.handle(ctx, p)
	t.d.handled(p)
}

// wait sets due for the first pending post.
func (t *turns) wait() {
	if t.due == nil && len(t.pending) > 0 {
		t.due = time.After(library.PostGrace - t.d.s.clock.Now().Sub(t.pending[0].At))
	}
}
