package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// wait holds the request until the question is no longer open, the timeout
// passes or the client leaves. The CLI calls it in a loop.
func (a *API) wait(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	id := r.PathValue("id")
	return a.holdUntilDecided(w, r, p.Owner, held{kind: spec.EventQuestionChanged, id: id}, func(ctx context.Context) (any, bool, error) {
		out, _, err := a.d.Library.QuestionState(ctx, actor(p), id)
		return forClient(r, specmap.WaitOutputToSpec(out)), out.Status == spec.QuestionOpen, err
	})
}

// timers end a held call (deadline) or have it read the state again.
type timers struct{ deadline, again <-chan time.Time }

// waitForChange blocks until an event of owner may have changed what the caller
// waits on or it is time to look again, or the deadline passed (last), or
// the client left (gone).
// A server that is stopping answers unavailable, so the agent asks again.
func (a *API) waitForChange(ctx context.Context, owner kernel.OwnerID, sub **eventlog.Subscription, t timers,
	changed func(eventlogdomain.Event) bool) (seq int64, last, gone bool, err error) {
	defer tracework.Waiting(ctx)()
	for {
		select {
		case <-ctx.Done():
			if a.streamBase.Err() != nil {
				return 0, false, true, kernel.Unavailable("the server is stopping; a wait goes on once it is back")
			}
			return 0, false, true, nil
		case <-t.deadline:
			return 0, true, false, nil
		case <-t.again:
			return 0, false, false, nil
		case <-(*sub).Lagged:
			(*sub).Close()
			*sub = a.d.Bus.SubscribeTo(owner, 64)
			return 0, false, false, nil
		case e := <-(*sub).C:
			if changed(e) {
				return e.Seq, false, false, nil
			}
		}
	}
}

// requestWait holds the call until the owner answers the agent's access
// request, the timeout passes or the client leaves; `cadenza open --wait`
// calls it in a loop.
func (a *API) requestWait(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	id := r.PathValue("id")
	return a.holdUntilDecided(w, r, p.Owner, held{kind: spec.EventAccessDecided, id: id}, func(ctx context.Context) (any, bool, error) {
		out, err := a.d.Library.AccessRequestState(ctx, actor(p), id)
		return specmap.OpenRequestOutputToSpec(out), out.Status == spec.OpenWaiting, err
	})
}

// shareWait holds the call until the owner answers the agent's publish or
// send request, the timeout passes or the client leaves; `cadenza wait`
// calls it in a loop.
func (a *API) shareWait(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	id := r.PathValue("id")
	return a.holdUntilDecided(w, r, p.Owner, held{kind: spec.EventPublishDecided, id: id, recheck: a.shareRecheck}, func(ctx context.Context) (any, bool, error) {
		out, err := a.d.Sharing.PublishRequestState(ctx, actor(p), id)
		return specmap.AgentShareOutputToSpec(out), out.Status == spec.ShareWaiting, err
	})
}

// held is what a held call waits for: an event of kind about id. recheck,
// when set, reads the state again that long after the call began or the event
// came, for an answer the agent may hear only later.
type held struct {
	kind, id string
	recheck  time.Duration
}

// again is a channel that ticks when the state is due to be read again; nil,
// which never does, without a recheck.
func (h held) again() (<-chan time.Time, func()) {
	if h.recheck <= 0 {
		return nil, func() {}
	}
	t := time.NewTimer(h.recheck)
	return t.C, func() { t.Stop() }
}

// holdUntilDecided answers with the state of a question or request once the
// owner has decided, and holds the call while it waits: until its event, its
// recheck, the timeout or the client leaving. At the timeout it
// reads the state again: the artifact may have been deleted meanwhile, which
// doesn't end the call at once because the owner can undo it.
func (a *API) holdUntilDecided(w http.ResponseWriter, r *http.Request, owner kernel.OwnerID, h held,
	state func(context.Context) (out any, waiting bool, err error)) error {
	return a.holdUntil(w, r, owner, h, func(e eventlogdomain.Event) bool { return e.Kind == h.kind && e.RefID == h.id }, state)
}

// holdFor is HoldOpen for a call that may be held for d: without any time it
// answers at once, holding nothing.
func (a *API) holdFor(owner kernel.OwnerID, d time.Duration) (leave func(), err error) {
	if d <= 0 {
		return func() {}, nil
	}
	return a.HoldOpen(owner)
}

// holdUntil is holdUntilDecided for any event that may change the state. A key
// that ended while the call was held gets no answer. A read that finds the
// artifact deleted, at another event or after missed ones, counts once the
// owner can hardly undo it (library.DeleteWatch).
func (a *API) holdUntil(w http.ResponseWriter, r *http.Request, owner kernel.OwnerID, h held, changed func(eventlogdomain.Event) bool,
	state func(context.Context) (out any, waiting bool, err error)) error {
	timeout := waitTimeout(r)
	leave, err := a.holdFor(owner, timeout)
	if err != nil {
		return err
	}
	defer leave()
	// Subscribe before reading so an answer between the read and the wait is not missed.
	sub := a.d.Bus.SubscribeTo(owner, 64)
	defer func() { sub.Close() }()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ctx, stop := a.StreamContext(r.Context())
	defer stop()
	last := timeout == 0
	var deleted library.DeleteWatch
	var work tracework.Wait
	defer work.End()
	read := r.Context()
	for {
		out, waiting, err := state(read)
		if timeout > 0 && (err != nil || !waiting || last) {
			if _, ended := a.authenticate(r.WithContext(read), spec.AuthSession); ended != nil {
				return ended // the reason comes before what else the state says
			}
		}
		next := h
		if deleted.Undoable(err, time.Now()) && !last {
			next.recheck = library.DeletedRead
		} else if err != nil {
			return err
		} else if !waiting || last {
			return ok(w, out)
		}
		var gone bool
		var seq int64
		work.Pause(r.Context(), r.Pattern)
		again, stopAgain := next.again()
		seq, last, gone, err = a.waitForChange(ctx, owner, &sub, timers{deadline: deadline.C, again: again}, changed)
		stopAgain()
		if gone || err != nil {
			return err
		}
		read = work.Resume(r.Context(), seq)
	}
}

const pageSize = 500

// events returns numbered changes after ?after=N for catching up. It stops at
// the bus's released number, so a change that commits late with a lower
// number than one already returned is never skipped.
func (a *API) events(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	q := r.URL.Query()
	after, _ := strconv.ParseInt(q.Get("after"), 10, 64)
	latestOnly, _ := strconv.ParseBool(q.Get("latest"))
	ctx := r.Context()
	upTo := a.d.Bus.Released() // read first: everything at or below it is committed
	reset := false
	if !latestOnly && after > 0 {
		oldest, err := a.d.Events.OldestSeq(ctx, p.Owner)
		if err != nil {
			return err
		}
		reset = after < oldest-1
	}
	if latestOnly || reset {
		latest, err := a.d.Events.LatestSeq(ctx, p.Owner)
		if err != nil {
			return err
		}
		return ok(w, spec.EventList{Events: []spec.Event{}, Reset: reset, Last: min(latest, upTo)})
	}
	evs, err := a.d.Events.ListEvents(ctx, p.Owner, after, pageSize)
	if err != nil {
		return err
	}
	out := spec.EventList{Events: make([]spec.Event, 0, len(evs)), Last: after}
	for _, e := range evs {
		if e.Seq > upTo {
			break
		}
		out.Events = append(out.Events, toSpecEvent(e))
		out.Last = e.Seq
	}
	return ok(w, out)
}

func toSpecEvent(e eventlogdomain.Event) spec.Event {
	return spec.Event{Seq: e.Seq, Kind: e.Kind, ThreadID: e.ThreadID, RefID: e.RefID, At: e.At.UnixMilli()}
}

// heartbeat keeps proxies from closing an idle stream.
const heartbeat = 20 * time.Second

// stream sends each change as a server-sent event. A client resumes with
// Last-Event-ID (or ?after=N); a client too far behind gets a "reset" event.
//
// Every change goes out once, in sequence order, even when transactions commit
// out of order: the stream subscribes first, reads stored changes
// only up to the subscription's From (all committed), then forwards live
// changes, which the bus delivers in order and only above From (eventlog.Bus).
func (a *API) stream(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	after, _ := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64)
	if after == 0 {
		after, _ = strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	}
	leave, err := a.HoldOpen(p.Owner)
	if err != nil {
		return err
	}
	defer leave()
	sub := a.d.Bus.SubscribeTo(p.Owner, 256)
	defer sub.Close()
	a.streams.Add(1)
	defer a.streams.Add(-1)
	token := a.credential(r)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	out := sse{w: w, rc: http.NewResponseController(w)}
	// Send the headers now: a client resuming with nothing to catch up on would
	// otherwise not see the stream open until the next change or heartbeat.
	if err := out.rc.Flush(); err != nil {
		return nil
	}
	ctx, stop := a.StreamContext(r.Context())
	defer stop()
	last, open := a.catchUp(ctx, out, p, after, sub.From)
	if open {
		tracework.Listen(ctx, r.Pattern)
		a.follow(ctx, out, p, token, sub, last)
	}
	return nil // write errors end the stream quietly; the client reconnects
}

// catchUp sends the stored changes after `after` and up to upTo, or "ready"
// to a client starting fresh, numbered so that it resumes from there if the
// connection drops before the first change. It returns the last number sent, and false when
// the stream must end.
func (a *API) catchUp(ctx context.Context, out sse, p *accessdomain.Principal, after, upTo int64) (int64, bool) {
	if after == 0 {
		return 0, out.send("ready", upTo, map[string]bool{"ready": true}) == nil
	}
	oldest, err := a.d.Events.OldestSeq(ctx, p.Owner)
	if err != nil {
		return after, false
	}
	if oldest > 0 && after < oldest-1 {
		_ = out.send("reset", 0, map[string]bool{"reset": true}) // closing anyway; the client reconnects either way
		return after, false
	}
	last := after
	for last < upTo {
		evs, err := a.d.Events.ListEvents(ctx, p.Owner, last, pageSize)
		if err != nil {
			return last, false
		}
		for _, e := range evs {
			if e.Seq > upTo {
				return last, true
			}
			if err := out.change(ctx, e); err != nil {
				return last, false
			}
			last = e.Seq
		}
		if len(evs) < pageSize {
			break
		}
	}
	return last, true
}

// follow forwards live changes after last until the client leaves, a write
// fails, the subscription lags or the sign-in is no longer valid. Each
// heartbeat re-checks the sign-in, so a signed-out, suspended or removed
// account stops receiving events within one check.
func (a *API) follow(ctx context.Context, out sse, p *accessdomain.Principal, token string, sub *eventlog.Subscription, last int64) {
	tick := time.NewTicker(a.recheck)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sub.Lagged:
			_ = out.send("reset", 0, map[string]bool{"reset": true}) // closing anyway; the client reconnects either way
			return
		case <-tick.C:
			if !a.stillSignedIn(ctx, token) {
				return
			}
			if out.ping() != nil {
				return
			}
		case e := <-sub.C:
			// A client may resume from a number above From (one it saw before a
			// restart); those changes are not sent twice.
			if e.Owner != p.Owner || e.Seq <= last {
				continue
			}
			if out.change(ctx, e) != nil {
				return
			}
			last = e.Seq
		}
	}
}

// stillSignedIn reports whether token still signs a person in: the session
// is not ended or expired, the account is not suspended or gone, and the
// device it belongs to is still there.
func (a *API) stillSignedIn(ctx context.Context, token string) bool {
	if token == "" || a.d.Access == nil {
		return false
	}
	return a.d.Access.StillSignedIn(ctx, token) == nil
}

// sse writes server-sent events, each with a fresh write deadline.
type sse struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

func (s sse) change(ctx context.Context, e eventlogdomain.Event) error {
	_, end := tracework.Delivery(ctx, "stream", e.Seq)
	defer end()
	return s.send("change", e.Seq, toSpecEvent(e))
}

func (s sse) send(event string, id int64, data any) error {
	if err := extendDeadline(s.rc); err != nil {
		return err
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if id > 0 {
		if _, err := fmt.Fprintf(s.w, "id: %d\n", id); err != nil { //nolint:gosec // G705: a number
			return err
		}
	}
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, b); err != nil {
		return err
	}
	return s.rc.Flush()
}

func (s sse) ping() error {
	if err := extendDeadline(s.rc); err != nil {
		return err
	}
	if _, err := fmt.Fprint(s.w, ": ping\n\n"); err != nil {
		return err
	}
	return s.rc.Flush()
}

// extendDeadline gives the next write two heartbeats to finish.
func extendDeadline(rc *http.ResponseController) error {
	return writeWithin(rc, heartbeat*2)
}

// writeWithin gives the next write d to finish. Writers that cannot set
// deadlines (test recorders) go without one.
func writeWithin(rc *http.ResponseController, d time.Duration) error {
	err := rc.SetWriteDeadline(time.Now().Add(d))
	if errors.Is(err, http.ErrNotSupported) {
		return nil
	}
	return err
}
