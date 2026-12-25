package mcphttp

import (
	"context"
	"encoding/json"
	"sync"
)

// runningCalls finds the call a client cancels: the notification comes as a
// request of its own, and the library, which keeps no sessions here, ignores
// it. Two clients that share a session key may use the same request id; a
// cancel then ends both waits, which only makes one ask again early.
type runningCalls struct {
	mu sync.Mutex
	by map[callID]map[*context.CancelFunc]struct{}
}

type callID struct{ session, request string }

// track returns the context a request's message runs with, which ends when
// the client cancels it, and the function that ends it. A cancel notification
// ends the call it names.
func (c *runningCalls) track(ctx context.Context, session string, raw []byte) (context.Context, func()) {
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			RequestID json.RawMessage `json:"requestId"`
		} `json:"params"`
	}
	// What can't be read here (a batch, a bad message) is the library's to answer.
	if err := json.Unmarshal(raw, &m); err != nil {
		return ctx, func() {}
	}
	switch m.Method {
	case "notifications/cancelled":
		c.cancel(callID{session, string(m.Params.RequestID)})
	case "tools/call":
		return c.add(ctx, callID{session, string(m.ID)})
	}
	return ctx, func() {}
}

func (c *runningCalls) add(ctx context.Context, id callID) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.by == nil {
		c.by = map[callID]map[*context.CancelFunc]struct{}{}
	}
	if c.by[id] == nil {
		c.by[id] = map[*context.CancelFunc]struct{}{}
	}
	c.by[id][&cancel] = struct{}{}
	return ctx, func() {
		cancel()
		c.mu.Lock()
		defer c.mu.Unlock()
		if delete(c.by[id], &cancel); len(c.by[id]) == 0 {
			delete(c.by, id)
		}
	}
}

func (c *runningCalls) cancel(id callID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for cancel := range c.by[id] {
		(*cancel)()
	}
}
