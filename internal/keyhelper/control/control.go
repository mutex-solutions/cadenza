// Package control is the key helper's control socket. Only the one allowed
// user's programs may speak on it: one line of JSON in, one line out, and after
// an open that was let in the bytes as they come. A request lives as long as
// the connection that asked for it, so this package notices at once when a
// program goes away. It writes no log: what passes here is for the program only.
package control

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"syscall"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

const (
	// maxLine is the longest line either way, with its line break.
	maxLine = 8 << 10
	// maxConnections is one asking program, all the connections its adapter
	// may open, and room for others that only ask.
	maxConnections = 64
	// firstWait is how long a new connection may say nothing. Later it may be
	// silent for as long as the program runs: its end is what counts.
	firstWait = 30 * time.Second
	// lineWait is how long a line may take from its first byte to its last,
	// and how long an answer may wait to be read.
	lineWait = 10 * time.Second
	// acceptPause is the rest after the system had no room for a connection.
	acceptPause = 100 * time.Millisecond
)

// Serve answers the connections of the user uid with h until ctx is over, then
// closes them all and waits for them. Any other user's connection is closed
// before a byte of it is read, root's too. It takes only a unix socket: the
// helper never listens on a network. It closes l.
func Serve(ctx context.Context, l net.Listener, uid uint32, h keyhelper.Handler) error {
	defer l.Close()
	if _, ok := l.(*net.UnixListener); !ok {
		return errors.New("the control socket is not a unix socket")
	}
	ctx, cancel := context.WithCancel(ctx)
	var running sync.WaitGroup
	defer running.Wait()
	defer cancel() // before the wait: an error ends the connections too
	defer context.AfterFunc(ctx, func() { _ = l.Close() })()

	places := make(chan struct{}, maxConnections)
	for {
		c, err := l.Accept()
		if ctx.Err() != nil {
			if err == nil {
				_ = c.Close()
			}
			return nil
		}
		if noRoom(err) {
			pause(ctx)
			continue
		}
		if err != nil {
			return fmt.Errorf("the control socket: %w", err)
		}
		if !allowed(c, uid) {
			_ = c.Close()
			continue
		}
		select {
		case places <- struct{}{}:
			running.Go(func() {
				defer func() { <-places }()
				talk(ctx, c, h)
			})
		default:
			_ = c.Close()
		}
	}
}

// allowed says whether the user uid opened c. A connection whose user cannot be
// read is not allowed: beside the error stands 0, and that is root's number.
func allowed(c net.Conn, uid uint32) bool {
	peer, err := peerUser(c)
	return err == nil && peer == uid
}

// noRoom is an error of Accept that passes: the next connection may work.
func noRoom(err error) bool {
	for _, passing := range []error{syscall.EMFILE, syscall.ENFILE, syscall.ENOBUFS, syscall.ENOMEM, syscall.ECONNABORTED} {
		if errors.Is(err, passing) {
			return true
		}
	}
	return false
}

func pause(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(acceptPause):
	}
}
