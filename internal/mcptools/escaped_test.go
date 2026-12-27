package mcptools

import (
	"sync"
	"testing"
)

func TestPendingMatchesEscapedID(t *testing.T) {
	p := &pending{ids: map[string]bool{}}
	p.cond = sync.NewCond(&p.mu)
	p.note([]byte(`{"id":"caf\u00e9","method":"ping"}`), true)
	if len(p.ids) != 1 {
		t.Fatal("ping not tracked")
	}
	p.note([]byte(`{"id":"café","result":{}}`), false)
	if len(p.ids) != 0 {
		t.Fatalf("pending after ping: %v", p.ids)
	}
}
