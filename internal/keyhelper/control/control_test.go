//go:build linux || darwin

package control

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func me() uint32 { return uint32(os.Getuid()) } //nolint:gosec // G115: a user's number

// socket is a control socket as the service manager makes it.
func socket(t *testing.T) (*net.UnixListener, string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "ctl") // t.TempDir can be longer than a socket's name may be
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	if err := os.Chmod(path, socketMode); err != nil {
		t.Fatal(err)
	}
	return l, path
}

// serve runs Serve for the test's time. end ends it and gives its error.
func serve(t *testing.T, uid uint32, h keyhelper.Handler) (path string, end func() error) {
	t.Helper()
	l, path := socket(t)
	ctx, cancel := context.WithCancel(context.Background())
	over := make(chan error, 1)
	go func() { over <- Serve(ctx, l, uid, h) }()
	var err error
	ended := false
	end = func() error {
		cancel()
		if !ended {
			err, ended = endOf(over), true
		}
		return err
	}
	t.Cleanup(func() { _ = end() })
	return path, end
}

// endOf waits for Serve, but not for ever: a connection left open holds it.
func endOf(over <-chan error) error {
	select {
	case err := <-over:
		return err
	case <-time.After(10 * time.Second):
		return errStillWaits
	}
}

var errStillWaits = errors.New("Serve still waits for a connection")

func dial(t *testing.T, path string) net.Conn {
	t.Helper()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestAnotherUserIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		uid     uint32
		answers bool
	}{"the allowed user": {me(), true}, "another user": {me() + 1, false}} {
		t.Run(name, func(t *testing.T) {
			h := &keytest.Handler{Reply: keywire.Reply{OK: true}}
			path, end := serve(t, c.uid, h)
			conn := dial(t, path)
			_, _ = io.WriteString(conn, `{"op":"hello"}`+"\n") // may be cut before it is written
			_, err := bufio.NewReader(conn).ReadBytes('\n')
			if (err == nil) != c.answers {
				t.Errorf("answered: %v, want %v", err, c.answers)
			}
			conn.Close()
			if err := end(); err != nil {
				t.Error(err)
			}
			if asked := len(h.Asked) > 0; asked != c.answers {
				t.Errorf("the handler was asked: %v", asked)
			}
		})
	}
}

// The error's user is 0: a check that forgot the error would let it in as root.
func TestAConnectionWithoutAUserIsRefused(t *testing.T) {
	c, other := net.Pipe()
	defer c.Close()
	defer other.Close()
	for _, uid := range []uint32{0, me()} {
		if allowed(c, uid) {
			t.Errorf("let in as user %d", uid)
		}
	}
}

// Every talk the parts agreed on, through a real socket.
func TestTalks(t *testing.T) {
	for _, talk := range keytest.Talks() {
		t.Run(talk.Name, func(t *testing.T) {
			at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
			v, _ := keytest.Example(keytest.NewIdentity(1), keywire.Context{Server: "https://cadenza.example", Account: "o_abcdefghijklmnopqrstuvwxy2", Machine: "m_abcdefghijklmnopqrstuvwxy2"}, at, keytest.StoryNamed("a key, from pairing to the end"))
			h := talk.Helper(v)
			h.OnOpen = func(_ context.Context, _ string, c net.Conn) error {
				_, err := io.WriteString(c, "raw")
				return errors.Join(err, c.Close())
			}
			path, _ := serve(t, me(), h)
			type end struct {
				net.Conn
				in *bufio.Reader
			}
			ends := map[string]end{}
			err := talk.Replay(v, func(on string, m keywire.Control) keywire.Reply {
				e, ok := ends[on]
				if !ok {
					c := dial(t, path)
					e = end{c, bufio.NewReader(c)}
					ends[on] = e
				}
				line, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				write(t, e, string(line)+"\n")
				reply := readReply(t, e.in)
				if m.Op == "open" && reply.OK {
					if b, err := io.ReadAll(e.in); err != nil || string(b) != "raw" {
						t.Errorf("behind the open: %q, %v", b, err)
					}
				}
				return reply
			})
			if err := errors.Join(err, h.Done()); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestNoMoreConnectionsThanPlaces(t *testing.T) {
	path, _ := serve(t, me(), &keytest.Handler{Reply: keywire.Reply{OK: true}})
	hello := func(c net.Conn) error {
		_, _ = io.WriteString(c, `{"op":"hello"}`+"\n") // may be cut before it is written
		_, err := bufio.NewReader(c).ReadBytes('\n')
		return err
	}
	var all []net.Conn
	for i := range maxConnections {
		c := dial(t, path)
		if err := hello(c); err != nil {
			t.Fatalf("connection %d: %v", i+1, err)
		}
		all = append(all, c)
	}
	if hello(dial(t, path)) == nil {
		t.Fatalf("connection %d was answered", maxConnections+1)
	}
	all[0].Close()
	for deadline := time.Now().Add(10 * time.Second); hello(dial(t, path)) != nil; { // its place is free soon
		if time.Now().After(deadline) {
			t.Fatal("the place of a closed connection stays taken")
		}
	}
}

func TestEndingClosesAndWaitsForEveryConnection(t *testing.T) {
	waiting, open := make(chan struct{}), make(chan struct{})
	over := make(chan string, 2)
	path, end := serve(t, me(), handler{
		do: func(ctx context.Context, m keywire.Control) keywire.Reply {
			if m.Op == "wait" {
				close(waiting)
				<-ctx.Done()
				over <- "wait"
			}
			return keywire.Reply{OK: true}
		},
		open: func(_ context.Context, _ string, c net.Conn) error {
			close(open)
			_, err := io.ReadAll(c) // knows nothing of the context
			over <- "open"
			return err
		},
	})
	write(t, dial(t, path), `{"op":"wait"}`+"\n")
	write(t, dial(t, path), `{"op":"open"}`+"\n")
	idle := dial(t, path)
	<-waiting
	<-open
	if err := end(); err != nil {
		t.Errorf("ended with %v", err)
	}
	if len(over) != 2 {
		t.Errorf("%d of 2 were waited for", len(over))
	}
	if _, err := idle.Read(make([]byte, 1)); err == nil {
		t.Error("an idle connection stays open")
	}
	if c, err := net.Dial("unix", path); err == nil {
		c.Close()
		t.Error("the socket still takes connections")
	}
}

func TestABrokenSocketEndsServe(t *testing.T) {
	l, path := socket(t)
	cut := make(chan struct{})
	over := make(chan error, 1)
	begun := make(chan struct{})
	go func() {
		over <- Serve(context.Background(), l, me(), handler{do: func(ctx context.Context, _ keywire.Control) keywire.Reply {
			close(begun)
			<-ctx.Done()
			close(cut)
			return keywire.Reply{}
		}})
	}()
	write(t, dial(t, path), `{"op":"wait"}`+"\n")
	<-begun
	l.Close()
	if err := endOf(over); err == nil || errors.Is(err, errStillWaits) {
		t.Errorf("the socket broke and Serve says %v", err)
	}
	if !isOver(cut) {
		t.Error("a connection outlived the socket")
	}
}

func TestOnlyAPassingErrorIsTriedAgain(t *testing.T) {
	accept := func(err error) error { return &net.OpError{Op: "accept", Err: os.NewSyscallError("accept", err)} }
	for _, err := range []error{syscall.EMFILE, syscall.ENFILE, syscall.ENOBUFS, syscall.ENOMEM, syscall.ECONNABORTED} {
		if !noRoom(accept(err)) {
			t.Errorf("%v ends the helper", err)
		}
	}
	for _, err := range []error{nil, net.ErrClosed, accept(syscall.EINVAL), accept(syscall.EBADF)} {
		if noRoom(err) {
			t.Errorf("%v is tried again for ever", err)
		}
	}
}

func TestNetworkSocketIsNeverServed(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second) // only if it is served
	defer cancel()
	if err := Serve(ctx, l, me(), &keytest.Handler{}); err == nil {
		t.Error("served on a network port")
	}
	if _, err := l.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Errorf("the port stays open: %v", err)
	}
	c, other := net.Pipe()
	defer c.Close()
	defer other.Close()
	if _, err := peerUser(c); err == nil {
		t.Error("a connection that is not from this computer has a user")
	}
}
