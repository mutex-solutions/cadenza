package access

import (
	"sync"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// mintKey identifies one agent session on one machine.
type mintKey struct {
	owner     kernel.OwnerID
	machineID string
	agent     string
	external  string
}

// mintCall is one in-flight MintSessionKey transaction; its followers wait
// for done and share the leader's result.
type mintCall struct {
	done chan struct{}
	out  SessionKeyOutput
	err  error
}

// mintGroups shares one mint across concurrent callers for the same agent
// session, so a loser never rekeys the key the winner is about to return.
type mintGroups struct {
	mu    sync.Mutex
	calls map[mintKey]*mintCall
}

func newMintGroups() *mintGroups {
	return &mintGroups{calls: map[mintKey]*mintCall{}}
}

// join returns the call in flight for key and whether this caller leads it.
func (g *mintGroups) join(key mintKey) (*mintCall, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if call, ok := g.calls[key]; ok {
		return call, false
	}
	call := &mintCall{done: make(chan struct{})}
	g.calls[key] = call
	return call, true
}

// leave forgets call once its leader finished. A newer call for the same key
// is left alone.
func (g *mintGroups) leave(key mintKey, call *mintCall) {
	g.mu.Lock()
	if g.calls[key] == call {
		delete(g.calls, key)
	}
	g.mu.Unlock()
}
