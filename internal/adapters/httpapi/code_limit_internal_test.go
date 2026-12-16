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
	req := httptest.NewRequest("POST", "/v1/pair/approve", nil)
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
