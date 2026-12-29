// Package connlimit serves HTTP so that a connection lasts only while
// somebody uses it: a client that stops reading an answer or sending a request
// is let go, and one address keeps only so many connections open that ask for
// nothing, and so many slow uploads.
//
// http.Server's own timeouts can't do this: WriteTimeout covers the whole
// answer, so it also ends a large file on a slow phone network and every event
// stream, and ReadTimeout does the same to a large upload.
package connlimit

import (
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

// writePart is how much is handed over under one deadline: at minRate a part
// takes well under a stall.
const writePart = 64 << 10

// Serve is srv.Serve on ln with these limits. An answer may take as long as it
// needs, and may pause as long as it likes: only waiting for the client counts.
// The same goes for a request's body once the handler reads it, whatever
// srv.ReadTimeout says; that one still bounds the headers and a body nobody
// reads.
func Serve(srv *http.Server, ln net.Listener) error {
	w := &waiting{most: maxWaiting}
	srv.ConnState = w.changed
	srv.Handler = (&arriving{most: maxArriving}).handler(srv.Handler)
	return srv.Serve(listener{ln})
}

type listener struct{ net.Listener }

func (l listener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &conn{Conn: c}, nil
}

// conn moves its write deadline on while bytes go out. A deadline the server
// or a handler sets still holds when it is the earlier one.
type conn struct {
	net.Conn
	mu  sync.Mutex
	set time.Time // the deadline set from outside; zero is none

	// Only Write uses it, and net/http writes one part at a time.
	writes pace
}

func (c *conn) Write(b []byte) (int, error) {
	done := 0
	for {
		n, err := c.writePart(b[done:min(len(b), done+writePart)])
		done += n
		if err != nil || done == len(b) {
			return done, err
		}
	}
}

// writePart writes some of b. Running out of time after some bytes went out
// is no error: the rest gets a new deadline.
func (c *conn) writePart(b []byte) (int, error) {
	left, err := c.writes.left()
	if err != nil {
		return 0, err
	}
	start := time.Now()
	outside, err := c.allow(start.Add(left))
	if err != nil {
		return 0, err
	}
	n, err := c.Conn.Write(b)
	c.writes.add(n, start)
	if n > 0 && !outside && errors.Is(err, os.ErrDeadlineExceeded) {
		return n, nil
	}
	return n, err
}

// allow sets the deadline of the next write and reports whether it is the one
// set from outside.
func (c *conn) allow(until time.Time) (outside bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.set.IsZero() && c.set.Before(until) {
		until, outside = c.set, true
	}
	return outside, c.Conn.SetWriteDeadline(until)
}

func (c *conn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.set = t
	return c.Conn.SetWriteDeadline(t)
}

func (c *conn) SetDeadline(t time.Time) error {
	if err := c.SetReadDeadline(t); err != nil {
		return err
	}
	return c.SetWriteDeadline(t)
}

// CloseWrite lets net/http end an answer before it closes the connection, so
// a client still sending gets to read it.
func (c *conn) CloseWrite() error {
	if w, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return w.CloseWrite()
	}
	return nil
}
