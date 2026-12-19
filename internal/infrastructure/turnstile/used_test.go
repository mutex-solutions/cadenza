package turnstile

import (
	"testing"
	"time"
)

// A used token is refused for its five-minute life, then forgotten.
func TestUsedTokensAreRememberedForTheirLife(t *testing.T) {
	u := newUsedTokens()
	t0 := time.Unix(1000, 0)
	if !u.claim("tok", t0) || u.claim("tok", t0.Add(tokenLife-time.Second)) {
		t.Fatal("a token was claimed twice within its life")
	}
	if !u.claim("tok", t0.Add(tokenLife)) || len(u.seen) != 1 {
		t.Fatalf("not forgotten after its life: %d kept", len(u.seen))
	}
}
