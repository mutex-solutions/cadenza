package httpapi

import (
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Only wrong codes stay counted: a busy owner or a benchmark approving real
// codes never runs out of the address's minute.
func TestCodeLimitKeepsWrongTriesOnly(t *testing.T) {
	clk := kernel.NewFakeClock(time.Unix(1000, 0))
	a := &API{limiter: newLimiter(clk)}
	req := httptest.NewRequest("POST", "/api/v1/pair/approve", nil)
	req.RemoteAddr = "192.0.2.1:4000"
	for i := 0; i < codesPerMinute*2; i++ {
		if err := a.takeCode(req); err != nil {
			t.Fatalf("successful try %d refused: %v", i+1, err)
		}
		a.codeTried(req, false)
	}
	for i := 0; i < codesPerMinute; i++ {
		if err := a.takeCode(req); err != nil {
			t.Fatalf("after %d wrong codes: %v", i, err)
		}
		a.codeTried(req, true)
	}
	if err := a.takeCode(req); err == nil {
		t.Fatal("the 21st try was allowed after 20 wrong codes")
	}
	clk.Advance(time.Minute)
	if err := a.takeCode(req); err != nil {
		t.Fatalf("after the minute: %v", err)
	}
}

// Codes sent at once are counted before any is checked, so a burst gets no
// more than the limit through.
func TestCodeLimitHoldsForABurst(t *testing.T) {
	a := &API{limiter: newLimiter(kernel.NewFakeClock(time.Unix(1000, 0)))}
	var through atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("POST", "/api/v1/trusted-devices/lookup", nil)
			req.RemoteAddr = "192.0.2.1:4000"
			<-start
			if a.takeCode(req) == nil {
				through.Add(1)
				a.codeTried(req, true)
			}
		}()
	}
	close(start)
	wg.Wait()
	if n := through.Load(); n != codesPerMinute {
		t.Fatalf("%d codes were checked in a burst, want %d", n, codesPerMinute)
	}
}

// Two addresses in one IPv6 /64 share one code-try budget.
func TestCodeLimitSharesAnIPv6Slash64(t *testing.T) {
	clk := kernel.NewFakeClock(time.Unix(1000, 0))
	a := &API{limiter: newLimiter(clk)}
	first := httptest.NewRequest("POST", "/api/v1/pair/approve", nil)
	first.RemoteAddr = "[2001:db8:1:2::1]:4000"
	second := httptest.NewRequest("POST", "/api/v1/pair/approve", nil)
	second.RemoteAddr = "[2001:db8:1:2:ffff::9]:4000"
	for i := 0; i < codesPerMinute; i++ {
		_ = a.takeCode(first)
		a.codeTried(first, true)
	}
	if err := a.takeCode(second); err == nil {
		t.Fatal("another address in the same /64 got a fresh code-try budget")
	}
}
