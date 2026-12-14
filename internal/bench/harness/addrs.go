package harness

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"
)

// Loopback source addresses for calls the server rate-limits per address.
// Linux routes all of 127.0.0.0/8 to the loopback interface; elsewhere only
// 127.0.0.1 works and those actions are skipped.
const (
	firstLoopback = 2
	lastLoopback  = 254
)

// addrPool hands out source addresses so each address stays under a
// per-minute limit for each endpoint.
type addrPool struct {
	mu       sync.Mutex
	used     map[string]int
	checked  bool
	rotating bool
	target   string
}

func newAddrPool(base string) *addrPool {
	return &addrPool{used: map[string]int{}, target: base[len("http://"):]}
}

// available reports whether calls can come from other loopback addresses.
func (p *addrPool) available(ctx context.Context) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.checked {
		p.checked = true
		d := net.Dialer{Timeout: time.Second, LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, firstLoopback)}}
		conn, err := d.DialContext(ctx, "tcp", p.target)
		if err == nil {
			conn.Close()
			p.rotating = true
		}
	}
	return p.rotating
}

// next returns the source address for the next call to endpoint, moving on
// after perAddr calls from one address.
func (p *addrPool) next(endpoint string, perAddr int) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := p.used[endpoint]
	p.used[endpoint]++
	last := firstLoopback + n/perAddr
	if last > lastLoopback {
		return "", fmt.Errorf("out of loopback addresses for %s", endpoint)
	}
	return fmt.Sprintf("127.0.0.%d", last), nil
}
