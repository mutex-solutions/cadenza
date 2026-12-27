package safedial

import (
	"context"
	"net"
	"time"
)

// Dialer opens connections to public addresses only, for a caller that
// speaks over them itself. The address is checked after DNS, on what is
// really dialled. It gives up after Options.Timeout; 0 means 10 seconds.
func Dialer(o Options) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if o.Timeout == 0 {
		o.Timeout = 10 * time.Second
	}
	d := &net.Dialer{Timeout: o.Timeout, Control: control(o.AllowLoopback)}
	return d.DialContext
}
