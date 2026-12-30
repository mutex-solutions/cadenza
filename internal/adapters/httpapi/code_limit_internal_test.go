package httpapi

import (
	"fmt"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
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

// Requests to connect count by the network whose kept ones are counted
// together; other calls without a sign-in by the /64, and IPv4 by the address.
func TestRequestsToConnectCountByNetwork(t *testing.T) {
	a := &API{limiter: newLimiter(kernel.NewFakeClock(time.Unix(1000, 0)))}
	try := func(endpoint, from string) error {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = from
		return a.publicLimit(spec.Endpoint{Name: endpoint, Auth: spec.AuthNone}, r)
	}
	for i := range 10 {
		for _, endpoint := range []string{"connection-request", "login"} {
			if err := try(endpoint, fmt.Sprintf("[2001:db8:1:%x::1]:4000", i)); err != nil {
				t.Fatalf("%s %d: %v", endpoint, i+1, err)
			}
		}
		if err := try("connection-request", "192.0.2.1:4000"); err != nil {
			t.Fatalf("IPv4 request %d: %v", i+1, err)
		}
	}
	for from, refused := range map[string]bool{"[2001:db8:1:ffff::1]:4000": true, "192.0.2.1:4000": true,
		"[2001:db8:2::1]:4000": false, "192.0.2.2:4000": false} {
		if err := try("connection-request", from); (err != nil) != refused {
			t.Errorf("another request from %s: %v", from, err)
		}
	}
	if err := try("login", "[2001:db8:1:ffff::1]:4000"); err != nil {
		t.Errorf("another call from the network: %v", err)
	}
}

func TestPairingAndWaitingDeviceNetworks(t *testing.T) {
	for _, endpoint := range []string{"pair-start", "trusted-device-request"} {
		key := func(ip string) string { return limitKey(endpoint, ip) }
		if key("2001:db8:1:1::1") != key("2001:db8:1:ffff::2") || key("2001:db8:1::1") == key("2001:db8:2::1") {
			t.Errorf("%s: expected one key per IPv6 /48", endpoint)
		}
		if key("192.0.2.1") == key("192.0.2.2") {
			t.Errorf("%s: distinct IPv4 addresses share a key", endpoint)
		}
	}
}

func TestPollsAndCancellationKeepAddressLimits(t *testing.T) {
	for _, endpoint := range []string{"pair-poll", "trusted-device-poll", "trusted-device-cancel"} {
		key := func(ip string) string { return limitKey(endpoint, ip) }
		if key("2001:db8:1:1::1") != key("2001:db8:1:1::2") || key("2001:db8:1:1::1") == key("2001:db8:1:2::1") {
			t.Errorf("%s: expected one key per IPv6 /64", endpoint)
		}
		if key("192.0.2.1") == key("192.0.2.2") {
			t.Errorf("%s: distinct IPv4 addresses share a key", endpoint)
		}
	}
}
