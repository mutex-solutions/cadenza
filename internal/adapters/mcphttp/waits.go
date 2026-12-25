package mcphttp

import (
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Wait holds the call until the question or request changes or d passes.
func (b *backend) Wait(ctx context.Context, id string, d time.Duration) (any, error) {
	if strings.HasPrefix(id, postPrefix) {
		return b.waitPosted(ctx, id, d)
	}
	if strings.HasPrefix(id, spec.PublishRequestPrefix) {
		var out spec.AgentShareOutput
		err := b.hold(d, spec.EventPublishDecided, id, func() (bool, error) { //nolint:contextcheck // hold follows the client, see backend.client
			o, err := b.d.Sharing.PublishRequestState(ctx, b.actor(), id)
			out = specmap.AgentShareOutputToSpec(o)
			return o.Status == spec.ShareWaiting, err
		}, nil)
		return out, err
	}
	var out library.WaitOutput
	err := b.hold(d, spec.EventQuestionChanged, id, func() (waiting bool, err error) { //nolint:contextcheck // hold follows the client, see backend.client
		out, _, err = b.d.Library.QuestionState(ctx, b.actor(), id)
		return out.Status == spec.QuestionOpen, err
	}, func(ctx context.Context) (taken bool, err error) {
		out, taken, err = b.takeAnswer(ctx, out)
		return taken, err
	})
	return specmap.WaitOutputToSpec(out), err
}

// waitPosted is the wait for all answers of a post. It counts against the
// account's open calls and ends when the client is gone or the server stops,
// and then acknowledges nothing.
func (b *backend) waitPosted(ctx context.Context, id string, d time.Duration) (any, error) { //nolint:contextcheck // the wait follows the client, see backend.client
	if b.d.HoldOpen != nil {
		leave, err := b.d.HoldOpen(b.p.Owner)
		if err != nil {
			return nil, err
		}
		defer leave()
	}
	listening, stop := b.client, func() {}
	if b.d.StreamContext != nil {
		listening, stop = b.d.StreamContext(listening)
	}
	defer stop()
	deadline := time.Now().Add(d)
	sub := b.subscribe()
	defer sub.close()
	return b.waitPost(ctx, listening, id, deadline, func(thread string) bool {
		return sub.napFor(listening, deadline, func(e eventlogdomain.Event) bool {
			return e.Kind == spec.EventQuestionChanged && e.ThreadID == thread
		})
	})
}

// takeAnswer marks the answer in out, if any, as delivered: a cloud agent
// gets files by signed link itself. One taken back at that moment is not
// taken, and the question is open again.
func (b *backend) takeAnswer(ctx context.Context, out library.WaitOutput) (_ library.WaitOutput, taken bool, err error) {
	if out.Answer == nil {
		return out, true, nil
	}
	err = b.d.Library.AckReplies(ctx, b.actor(), 0, []string{out.Answer.ID})
	if kernel.Is(err, kernel.KindNotFound) {
		return library.WaitOutput{QuestionID: out.QuestionID, Status: spec.QuestionOpen}, false, nil
	}
	return out, err == nil, err
}

// RequestState holds the call until the owner answers the request or d passes.
func (o opener) RequestState(ctx context.Context, id string, d time.Duration) (spec.OpenRequestOutput, error) {
	var out spec.OpenRequestOutput
	err := o.b.hold(d, spec.EventAccessDecided, id, func() (bool, error) { //nolint:contextcheck // hold follows the client, see backend.client
		s, err := o.b.d.Library.AccessRequestState(ctx, o.b.actor(), id)
		out = specmap.OpenRequestOutputToSpec(s)
		return s.Status == spec.OpenWaiting, err
	}, nil)
	return out, err
}

// hold reads the state of what id names until it no longer waits or d passes:
// again as soon as an event of kind about it arrives, and at least every
// second. It counts against the account's open calls. When the client is gone
// or the server stops it ends on the state read last, so an answer that comes
// later stays new. A key that ended during the wait gets no answer. take, if
// any, takes the answer while the caller still listens; when it finds none
// left to take the wait goes on.
func (b *backend) hold(d time.Duration, kind, id string, state func() (waiting bool, err error), take func(context.Context) (taken bool, err error)) error {
	if b.d.HoldOpen != nil {
		leave, err := b.d.HoldOpen(b.p.Owner)
		if err != nil {
			return err
		}
		defer leave()
	}
	ctx, stop := b.client, func() {}
	if b.d.StreamContext != nil {
		ctx, stop = b.d.StreamContext(ctx)
	}
	defer stop()
	deadline := time.Now().Add(d)
	sub := b.subscribe()
	defer sub.close()
	for {
		waiting, err := state()
		if err != nil {
			return b.endedOr(ctx, err)
		}
		if !waiting {
			if taken, err := b.handOver(ctx, take); taken || err != nil {
				return err
			}
		}
		if !time.Now().Before(deadline) || !sub.nap(ctx, deadline, kind, id) {
			return nil
		}
	}
}

// handOver checks the key again and takes the answer. ctx ends with the
// caller, and then nothing is taken.
func (b *backend) handOver(ctx context.Context, take func(context.Context) (bool, error)) (taken bool, err error) {
	_, err = b.d.Access.Authenticate(ctx, b.key)
	if err == nil {
		if take == nil {
			return true, nil
		}
		taken, err = take(ctx)
	}
	if err != nil && ctx.Err() != nil {
		return false, kernel.Unavailable("the wait ended before you got the answer").WithFix("make the same call again; the answer is still there")
	}
	return taken, err
}

// endedOr is err, or that the key ended: that comes before what else the state
// of a wait says.
func (b *backend) endedOr(ctx context.Context, err error) error {
	if _, ended := b.d.Access.Authenticate(ctx, b.key); kernel.Is(ended, kernel.KindUnauthorized) {
		return ended
	}
	return err
}

// waker wakes a polling wait when an event names what it waits on; without
// a bus it only sleeps.
type waker struct {
	bus *eventlog.Bus
	sub *eventlog.Subscription
}

func (b *backend) subscribe() *waker {
	w := &waker{bus: b.d.Bus}
	if w.bus != nil {
		w.sub = w.bus.Subscribe(64)
	}
	return w
}

func (w *waker) close() {
	if w.sub != nil {
		w.sub.Close()
	}
}

// nap waits up to a second (or until deadline) for an event of kind about
// ref; false when ctx ended.
func (w *waker) nap(ctx context.Context, deadline time.Time, kind, ref string) bool {
	return w.napFor(ctx, deadline, func(e eventlogdomain.Event) bool { return e.Kind == kind && e.RefID == ref })
}

// napFor is nap for the events about says it waits on.
func (w *waker) napFor(ctx context.Context, deadline time.Time, about func(eventlogdomain.Event) bool) bool {
	t := time.NewTimer(min(time.Second, time.Until(deadline)))
	defer t.Stop()
	var events <-chan eventlogdomain.Event
	var lagged <-chan struct{}
	if w.sub != nil {
		events, lagged = w.sub.C, w.sub.Lagged
	}
	for {
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			return ctx.Err() == nil
		case <-lagged:
			w.sub.Close()
			w.sub = w.bus.Subscribe(64)
			return ctx.Err() == nil
		case e := <-events:
			if about(e) {
				return ctx.Err() == nil
			}
		}
	}
}
