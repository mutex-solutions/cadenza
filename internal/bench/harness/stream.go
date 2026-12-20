package harness

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Limits of the stream watcher.
const (
	streamWait = 5 * time.Second  // how long a change may take to arrive
	streamKeep = 30 * time.Second // how long unclaimed arrivals are kept
)

// watcher reads the owner's server-sent event stream and notes when each
// change arrived, by the id it refers to.
type watcher struct {
	cancel context.CancelFunc
	done   chan struct{}

	mu      sync.Mutex
	arrived map[string]time.Time
	wake    chan struct{}
	err     error
}

func watch(ctx context.Context, base, token string) (*watcher, error) {
	ctx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/api/v1/events/stream", nil)
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		cancel()
		return nil, fmt.Errorf("event stream: status %d", res.StatusCode)
	}
	w := &watcher{cancel: cancel, done: make(chan struct{}), arrived: map[string]time.Time{}, wake: make(chan struct{})}
	go w.read(res)
	return w, nil
}

func (w *watcher) read(res *http.Response) {
	defer close(w.done)
	defer res.Body.Close()
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var e spec.Event
		if json.Unmarshal([]byte(data), &e) != nil || e.RefID == "" {
			continue
		}
		w.note(e.RefID, time.Now())
	}
	err := sc.Err()
	if err == nil {
		err = io.EOF
	}
	w.mu.Lock()
	w.err = fmt.Errorf("event stream ended: %w", err)
	w.mu.Unlock()
}

func (w *watcher) note(ref string, at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.arrived[ref] = at
	for k, t := range w.arrived {
		if at.Sub(t) > streamKeep {
			delete(w.arrived, k)
		}
	}
	close(w.wake)
	w.wake = make(chan struct{})
}

// await returns when the change about ref arrived, waiting if it has not yet.
func (w *watcher) await(ctx context.Context, ref string) (time.Time, error) {
	timeout := time.NewTimer(streamWait)
	defer timeout.Stop()
	for {
		w.mu.Lock()
		at, ok := w.arrived[ref]
		wake, err := w.wake, w.err
		if ok {
			delete(w.arrived, ref)
		}
		w.mu.Unlock()
		switch {
		case ok:
			return at, nil
		case err != nil:
			return time.Time{}, err
		}
		select {
		case <-wake:
		case <-timeout.C:
			return time.Time{}, fmt.Errorf("change %s not on the stream after %v", ref, streamWait)
		case <-ctx.Done():
			return time.Time{}, ctx.Err()
		}
	}
}

func (w *watcher) close() {
	w.cancel()
	<-w.done
}
