package mcptools

import (
	"sync"
	"testing"
)

func TestPendingTracksLegacyBatch(t *testing.T) {
	p := &pending{ids: map[string]bool{}}
	p.cond = sync.NewCond(&p.mu)
	p.note([]byte(` [{"id":4,"method":"tools/call"},{"method":"notifications/initialized"},{"id":5,"method":"ping"}]`), true)
	if len(p.ids) != 2 {
		t.Fatalf("pending batch: %v, want two calls", p.ids)
	}
	p.note([]byte(`[{"id":5,"result":{}},{"id":4,"error":{"code":-1}}]`), false)
	if len(p.ids) != 0 {
		t.Fatalf("pending after batch reply: %v", p.ids)
	}
}
