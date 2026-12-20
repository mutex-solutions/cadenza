package httpapi

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// limitCodes only counts failed tries: a busy owner or a benchmark approving
// real codes never runs out of the address's minute.
func TestCodeLimitCountsFailedTriesOnly(t *testing.T) {
	clk := kernel.NewFakeClock(time.Unix(1000, 0))
	a := &API{limiter: newLimiter(clk)}
	req := httptest.NewRequest("POST", "/api/v1/pair/approve", nil)
	req.RemoteAddr = "192.0.2.1:4000"
	for i := 0; i < codesPerMinute*2; i++ {
		if err := a.limitCodes(req); err != nil {
			t.Fatalf("successful try %d refused: %v", i+1, err)
		}
	}
	for i := 0; i < codesPerMinute-1; i++ {
		a.codeFailed(req)
		if err := a.limitCodes(req); err != nil {
			t.Fatalf("after %d wrong codes: %v", i+1, err)
		}
	}
	a.codeFailed(req)
	if err := a.limitCodes(req); err == nil {
		t.Fatal("the 21st try was allowed after 20 wrong codes")
	}
	clk.Advance(time.Minute)
	if err := a.limitCodes(req); err != nil {
		t.Fatalf("after the minute: %v", err)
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
		a.codeFailed(first)
	}
	if err := a.limitCodes(second); err == nil {
		t.Fatal("another address in the same /64 got a fresh code-try budget")
	}
}
