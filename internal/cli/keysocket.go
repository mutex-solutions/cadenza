package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	keyLineSize   = 8 << 10          // the longest line either side may send
	keyWhySize    = 64               // the longest reason the helper gives
	keyDialTime   = 5 * time.Second  // to reach the helper
	keyAnswerTime = 30 * time.Second // to answer; it may check the computer first
	keyWaitTime   = 11 * time.Minute // to wait for the person; the helper gives up after ten
)

// keySocketPath is the key helper's socket on this system; tests have their own.
var keySocketPath = keywire.SocketPath(runtime.GOOS)

// keySock is one connection to the key helper. A request for a key lives only
// as long as the connection that asked for it.
type keySock struct {
	conn *keyConn
	left func() error // says why the command that opened it is over

	mu  sync.Mutex
	err error // why no more messages can go over it
}

// keyConn is the connection, with what was read ahead of the last line.
type keyConn struct {
	net.Conn
	in     *bufio.Reader
	forget func() bool
}

func (c *keyConn) Read(p []byte) (int, error) { return c.in.Read(p) }

func (c *keyConn) CloseWrite() error { return closeWrite(c.Conn) }

func (c *keyConn) Close() error {
	c.forget()
	return c.Conn.Close()
}

// keySocket opens a connection to the key helper. It is closed when ctx ends,
// and by closing Raw.
func (a *App) keySocket(ctx context.Context) (*keySock, error) {
	if keySocketPath == "" {
		return nil, kernel.Unavailable("the key helper doesn't run on this system")
	}
	c, err := (&net.Dialer{Timeout: keyDialTime}).DialContext(ctx, "unix", keySocketPath)
	if ctx.Err() != nil {
		if err == nil {
			c.Close()
		}
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, kernel.Unavailable("the key helper doesn't answer on this computer")
	}
	return newKeySock(ctx, c), nil
}

func newKeySock(ctx context.Context, c net.Conn) *keySock {
	return &keySock{left: ctx.Err, conn: &keyConn{Conn: c, in: bufio.NewReaderSize(c, keyLineSize+1),
		forget: context.AfterFunc(ctx, func() { c.Close() })}}
}

// Raw is the connection itself, for the bytes after an open the helper let in,
// and to close it.
func (k *keySock) Raw() net.Conn { return k.conn }

// Do sends one message and reads the answer. After a mistake of either side,
// and after an open that was let in, no other message can follow.
func (k *keySock) Do(m keywire.Control) (keywire.Reply, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return keywire.Reply{}, k.err
	}
	line, err := json.Marshal(m)
	if err != nil || len(line) >= keyLineSize {
		return keywire.Reply{}, kernel.Invalid("the message to the key helper is too long")
	}
	reply, ok := k.talk(append(line, '\n'), m.Op)
	if !ok {
		k.conn.Close()
		if k.err = k.left(); k.err == nil {
			// Nothing of what came is said: the pass may be in it.
			k.err = kernel.Unavailable("the key helper gave no answer")
		}
		return keywire.Reply{}, k.err
	}
	if m.Op == "open" && reply.OK {
		k.err = kernel.Unavailable("the connection to the key helper is in use")
	}
	return reply, nil
}

func (k *keySock) talk(line []byte, op string) (reply keywire.Reply, ok bool) {
	limit := keyAnswerTime
	if op == "wait" {
		limit = keyWaitTime
	}
	if k.conn.SetDeadline(time.Now().Add(limit)) != nil {
		return keywire.Reply{}, false
	}
	if _, err := k.conn.Write(line); err != nil {
		return keywire.Reply{}, false
	}
	answer, err := k.conn.in.ReadSlice('\n') // no longer than the reader's size
	if err != nil {
		return keywire.Reply{}, false
	}
	reply, ok = readKeyReply(answer)
	return reply, ok && k.conn.SetDeadline(time.Time{}) == nil
}

// readKeyReply reads an answer. A refusal without a reason is none, and a
// reason is one word: it may come from the server, and ends in a terminal.
func readKeyReply(line []byte) (keywire.Reply, bool) {
	var r keywire.Reply
	if json.Unmarshal(line, &r) != nil || !r.OK && r.Why == "" ||
		len(r.Why) > keyWhySize || strings.Trim(r.Why, "abcdefghijklmnopqrstuvwxyz_") != "" {
		return keywire.Reply{}, false
	}
	return r, true
}

// closeWrite tells the other end that nothing more comes.
func closeWrite(c net.Conn) error {
	if half, ok := c.(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}
	return nil
}
