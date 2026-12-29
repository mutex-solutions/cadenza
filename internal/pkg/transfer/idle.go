// Package transfer bounds time without progress, not the length of a file transfer.
package transfer

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

// Idle is the maximum pause for an ordinary storage request.
const Idle = time.Minute

// Watch cancels an operation if neither end moves bytes for idle.
func Watch(parent context.Context, idle time.Duration) (context.Context, *Watchdog) {
	ctx, cancel := context.WithCancelCause(parent)
	w := &Watchdog{idle: idle, cancel: cancel}
	if idle <= 0 {
		cancel(context.DeadlineExceeded)
	} else {
		w.timer = time.AfterFunc(idle, func() { cancel(context.DeadlineExceeded) })
	}
	return ctx, w
}

// Watchdog shares an idle timer across the readers of one transfer.
type Watchdog struct {
	mu     sync.Mutex
	timer  *time.Timer
	idle   time.Duration
	cancel context.CancelCauseFunc
}

// Stop releases the timer and cancels the operation.
func (w *Watchdog) Stop() {
	w.mu.Lock()
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	w.mu.Unlock()
	w.cancel(nil)
}

func (w *Watchdog) progress() { w.allow(w.idle) }

func (w *Watchdog) allow(d time.Duration) {
	w.mu.Lock()
	if w.timer != nil {
		w.timer.Reset(d)
	}
	w.mu.Unlock()
}

// Reader renews the idle allowance only when r provides bytes.
func (w *Watchdog) Reader(r io.Reader) io.Reader { return reader{r, w} }

type reader struct {
	src   io.Reader
	watch *Watchdog
}

func (r reader) Read(p []byte) (int, error) {
	n, err := r.src.Read(p)
	if n > 0 {
		r.watch.progress()
	}
	return n, err
}

// Client watches the request through the last read of the response. Wrap the
// HTTP bodies here, after signing, so the SDK can still rewind uploads.
type Client struct {
	Base interface {
		Do(*http.Request) (*http.Response, error)
	}
	Idle time.Duration
	// Answer is how long the answer may take once the whole request body was
	// read, if longer than Idle: part of it may still be on its way.
	Answer time.Duration
}

// Do starts the timer before waiting for headers. Close the response body to stop it.
func (c Client) Do(req *http.Request) (*http.Response, error) {
	ctx, w := Watch(req.Context(), c.Idle)
	req = req.WithContext(ctx)
	if req.Body != nil && req.Body != http.NoBody {
		req.Body = struct {
			io.Reader
			io.Closer
		}{sending{w.Reader(req.Body), w, max(c.Idle, c.Answer)}, req.Body}
	}
	res, err := c.Base.Do(req)
	if err != nil {
		w.Stop()
		if errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
			return nil, context.DeadlineExceeded
		}
		return nil, err
	}
	w.progress()
	res.Body = &response{w.Reader(res.Body), res.Body, w}
	return res, nil
}

// sending is a request body; at its end the wait for the answer begins.
type sending struct {
	io.Reader
	watch  *Watchdog
	answer time.Duration
}

func (s sending) Read(p []byte) (int, error) {
	n, err := s.Reader.Read(p)
	if errors.Is(err, io.EOF) {
		s.watch.allow(s.answer)
	}
	return n, err
}

type response struct {
	io.Reader
	body  io.Closer
	watch *Watchdog
}

func (r *response) Close() error {
	defer r.watch.Stop()
	return r.body.Close()
}
