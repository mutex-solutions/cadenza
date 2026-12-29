package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestDraftLimitCountsLongSearchesWithoutSplitting(t *testing.T) {
	a := API{limiter: newLimiter(kernel.NewFakeClock(time.Unix(100, 0)))}
	p := &accessdomain.Principal{Owner: "owner"}
	e := spec.Endpoint{Name: "drafts"}
	allocs := func(q string) float64 {
		r := httptest.NewRequest("GET", "/api/v1/drafts?q="+q, nil)
		return testing.AllocsPerRun(5, func() {
			if err := a.accountLimit(e, r, p); err != nil {
				t.Fatal(err)
			}
		})
	}
	plain := allocs(strings.Repeat("a", 2*kernel.MaxParamBytes))
	spaced := allocs(strings.Repeat("a-", kernel.MaxParamBytes))
	if spaced > plain+2 {
		t.Fatalf("one word: %.0f allocations, many words: %.0f", plain, spaced)
	}
}
