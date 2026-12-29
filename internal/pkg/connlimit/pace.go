package connlimit

import (
	"os"
	"time"
)

const (
	// stall is how long a client may move no byte at all of an answer or of
	// what it sends.
	stall = 2 * time.Minute
	// minRate is the least a client moves, in bytes per second, counting only
	// the time the server waits for it beyond the first stall. It is far below
	// a slow phone network.
	minRate = 2 << 10
)

// pace is how a client keeps up with one connection's answers, or with one
// request's body.
type pace struct {
	moved  int64
	waited time.Duration
}

// left is how long the server waits for the client's next bytes.
func (p *pace) left() (time.Duration, error) {
	left := stall + time.Duration(p.moved/minRate)*time.Second - p.waited
	if left <= 0 {
		return 0, os.ErrDeadlineExceeded
	}
	return min(left, stall), nil
}

func (p *pace) add(n int, since time.Time) {
	p.waited += time.Since(since)
	p.moved += int64(n)
}
