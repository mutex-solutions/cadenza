package cli

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// peersAre says whose the first connections are. The rest are this user's: a
// test opens them once came returns.
func peersAre(t *testing.T, first int, uid uint32, err error) (came func()) {
	t.Helper()
	old := keyPeerUser
	t.Cleanup(func() { keyPeerUser = old })
	var asked atomic.Int32
	all := make(chan struct{})
	keyPeerUser = func(net.Conn) (uint32, error) {
		n := int(asked.Add(1))
		if n == first {
			close(all)
		}
		if n <= first {
			return uid, err
		}
		return uint32(os.Geteuid()), nil //nolint:gosec // never negative where there is a helper
	}
	return func() {
		t.Helper()
		select {
		case <-all:
		case <-time.After(10 * time.Second):
			t.Fatalf("only %d of %d connections were looked at", asked.Load(), first)
		}
	}
}

func isClosed(c net.Conn) bool {
	_, err := io.ReadAll(c)
	return !errors.Is(err, os.ErrDeadlineExceeded)
}

// Another user may connect as often as they like: this user's program still
// gets in, and the helper hears of nobody else.
func TestAnotherUsersConnectionsTakeNoPlace(t *testing.T) {
	const others = 2 * keyConns
	for about, c := range map[string]struct {
		uid uint32
		err error
	}{"another user": {uint32(os.Geteuid()) + 1, nil}, "root": {0, nil}, "gone already": {0, errPeerGone}} { //nolint:gosec // as above
		if about == "root" && os.Geteuid() == 0 {
			continue
		}
		t.Run(about, func(t *testing.T) {
			came := peersAre(t, others, c.uid, c.err)
			opened, leave := make(chan struct{}, others+1), make(chan struct{})
			openerAt(t, keywire.Reply{OK: true}, func(_ context.Context, _ string, c net.Conn) error {
				opened <- struct{}{}
				<-leave
				_, _ = io.WriteString(c, "the package")
				return c.Close()
			})
			addr, _ := testAdapter(t)
			var crowd []net.Conn
			for range others {
				crowd = append(crowd, programAt(t, addr))
			}
			came()
			mine := programAt(t, addr)
			select {
			case <-opened:
			case <-time.After(10 * time.Second):
				t.Fatal("the program never got in")
			}
			close(leave)
			if got, err := io.ReadAll(mine); string(got) != "the package" {
				t.Errorf("the program got %q, %v", got, err)
			}
			for _, c := range crowd {
				if !isClosed(c) {
					t.Fatal("another user's connection stays open")
				}
			}
			if n := len(opened); n != 0 {
				t.Errorf("the helper heard of %d more connections", n)
			}
		})
	}
}

// Nobody knows whose the first ones are. They share their places, wait for
// each other, and leave room for the program.
func TestConnectionsOfNobodyKnownLeaveRoom(t *testing.T) {
	const crowd = keyLine + 3 // three more than may wait
	came := peersAre(t, crowd, 0, errPeerUser)
	opened, leave := make(chan struct{}, crowd+keyConns), make(chan struct{})
	openerAt(t, keywire.Reply{OK: true}, func(_ context.Context, _ string, c net.Conn) error {
		opened <- struct{}{}
		<-leave
		return c.Close()
	})
	addr, _ := testAdapter(t)
	over := make(chan struct{}, crowd)
	for range crowd {
		c := programAt(t, addr)
		go func() {
			_, _ = io.Copy(io.Discard, c)
			c.Close()
			over <- struct{}{}
		}()
	}
	came()
	for range crowd - keyLine { // one more than may wait is closed
		<-over
	}
	for range keyUnsure {
		<-opened
	}
	for i := range keyConns { // this user's
		programAt(t, addr)
		select {
		case <-opened:
		case <-time.After(10 * time.Second):
			t.Fatalf("they keep the program's connection %d out", i+1)
		}
	}
	if n, closed := len(opened), len(over); n != 0 || closed != 0 {
		t.Errorf("%d more than their share got in, and %d that may wait are closed", n, closed)
	}
	close(leave)
	for range keyLine - keyUnsure { // everybody who waits has a turn
		<-opened
	}
}

// Where nobody is ever known, an npm install keeps its 15 connections open
// between its requests, and curl or git beside it get in all the same.
func TestWhereNobodyIsKnownAnInstallHasItsConnections(t *testing.T) {
	peersAre(t, keyConns, 0, errPeerUser)
	opened, leave := make(chan struct{}, keyConns), make(chan struct{})
	openerAt(t, keywire.Reply{OK: true}, func(_ context.Context, _ string, c net.Conn) error {
		opened <- struct{}{}
		<-leave
		return c.Close()
	})
	defer close(leave)
	addr, _ := testAdapter(t)
	for i := range 15 + 9 {
		programAt(t, addr)
		select {
		case <-opened:
		case <-time.After(10 * time.Second):
			t.Fatalf("connection %d waits for another one to end", i+1)
		}
	}
}

// The limits are said as numbers: the other tests compare with the constants.
// The helper lets 40 wait without the pass, 16 more than nobody known may
// have, and takes 64 in all.
func TestKeyConnectionLimits(t *testing.T) {
	if keyConns != 32 || keyUnsure != 24 || keyLine != 32 || keyAsks != 128 {
		t.Errorf("%d, %d, %d, %d", keyConns, keyUnsure, keyLine, keyAsks)
	}
}

func asksForPeers(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the key helper doesn't run here")
	}
}

// joined is a connection and its other end, which the test may close.
func joined(t *testing.T) (l net.Listener, program, taken net.Conn) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	program = programAt(t, l.Addr().String())
	if taken, err = l.Accept(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { taken.Close() })
	return l, program, taken
}

// The system itself says whose a connection is.
func TestTheSystemKnowsTheOtherEnd(t *testing.T) {
	asksForPeers(t)
	_, program, taken := joined(t)
	if uid, err := peerUser(taken); err != nil || int(uid) != os.Geteuid() {
		t.Fatalf("%d, %v; this is %d%s", uid, err, os.Geteuid(), peerFacts(taken, os.Getpid()))
	}
	if who := keyPeerOf(taken); who != ownPeer {
		t.Errorf("this user's own connection is %d", who)
	}
	// Closed at once, without a goodbye. Now this user's listener stands at
	// its address: it isn't the one who connected.
	if err := program.(*net.TCPConn).SetLinger(0); err != nil {
		t.Fatal(err)
	}
	at := program.LocalAddr().String()
	program.Close()
	_, _ = io.ReadAll(taken) // until it is really gone
	want := errPeerGone
	if runtime.GOOS == "darwin" {
		want = errPeerUser // it doesn't tell of what it doesn't show
	}
	for _, about := range []string{"nothing at its address", "a listener at its address"} {
		if uid, err := peerUser(taken); !errors.Is(err, want) {
			t.Errorf("%s: %d, %v", about, uid, err)
		}
		if l, err := net.Listen("tcp4", at); err == nil {
			defer l.Close()
		}
	}
}

func TestWithoutAnAnswerNobodyKnowsTheUser(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	if who := keyPeerOf(a); who != unknownPeer {
		t.Errorf("a pipe is %d", who)
	}
	asksForPeers(t)
	// The port's own socket isn't there: the system doesn't know enough.
	l, program, taken := joined(t)
	l.Close()
	_ = program.(*net.TCPConn).SetLinger(0)
	program.Close()
	_, _ = io.ReadAll(taken)
	if _, err := peerUser(taken); !errors.Is(err, errPeerUser) {
		t.Errorf("%v", err)
	}
}

// Programs of their own, not a socket of this process: a Mac tells of the two
// in different ways. Each is known as soon as it is taken.
func TestAProgramOfThisUserIsKnown(t *testing.T) {
	asksForPeers(t)
	for _, name := range []string{"curl", "nc"} {
		t.Run(name, func(t *testing.T) {
			path, err := exec.LookPath(name)
			if err != nil {
				if runtime.GOOS == "darwin" {
					t.Errorf("every Mac has it: %v", err)
				}
				t.Skip("not on this computer")
			}
			for i := range 5 {
				l, err := net.Listen("tcp4", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer l.Close()
				_, port, _ := net.SplitHostPort(l.Addr().String())
				args := []string{"127.0.0.1", port}
				if name == "curl" {
					args = []string{"-q", "-sS", "--noproxy", "*", "-m", "30", "http://127.0.0.1:" + port}
				}
				cmd := exec.CommandContext(t.Context(), path, args...)
				in, err := cmd.StdinPipe() // nc ends with it
				if err != nil {
					t.Fatal(err)
				}
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				defer func() {
					in.Close()
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}()
				_ = l.(*net.TCPListener).SetDeadline(time.Now().Add(30 * time.Second))
				c, err := l.Accept()
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				began := time.Now()
				uid, err := peerUser(c)
				took := time.Since(began)
				if err != nil || int(uid) != os.Geteuid() {
					t.Fatalf("start %d: user %d, %v after %s; this is %d%s", i+1, uid, err, took, os.Geteuid(), peerFacts(c, cmd.Process.Pid))
				}
				t.Logf("start %d: known after %s", i+1, took)
			}
		})
	}
}
