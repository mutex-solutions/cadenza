package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// helperAt puts a key helper on this test's socket: serve gets each
// connection. All are over when the test is.
func helperAt(t *testing.T, serve func(c net.Conn)) {
	t.Helper()
	if keywire.SocketPath(runtime.GOOS) == "" {
		t.Skip("there is no key helper for this system: `cadenza key` ends before it looks for one (TestKeyCommandWithoutAHelperForTheSystem)")
	}
	dir, err := os.MkdirTemp("/tmp", "k") // t.TempDir is too long for a socket, and TMPDIR may be
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	old := keySocketPath
	t.Cleanup(func() { keySocketPath = old })
	keySocketPath = filepath.Join(dir, "s")
	l, err := net.Listen("unix", keySocketPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go serve(c)
		}
	}()
}

func handlerAt(t *testing.T, h keyhelper.Handler) {
	helperAt(t, func(c net.Conn) { _ = keytest.Serve(context.Background(), c, h) })
}

func testSock(t *testing.T) *keySock {
	t.Helper()
	k, err := (&App{}).keySocket(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { k.Raw().Close() })
	return k
}

func isUnavailable(err error) bool {
	var e *kernel.Error
	return errors.As(err, &e) && e.Kind == kernel.KindUnavailable
}

// exampleValues are examples for every name in the talks.
func exampleValues() keytest.Values {
	v, _ := keytest.Example(keytest.NewIdentity(1), keywire.Context{Server: "https://cadenza.example", Account: "o_abcdefghijklmnopqrstuvwxy2",
		Machine: "m_abcdefghijklmnopqrstuvwxy2"}, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), keytest.Story{})
	return v
}

func TestKeySocketPlaysEveryTalk(t *testing.T) {
	for _, talk := range keytest.Talks() {
		t.Run(talk.Name, func(t *testing.T) {
			v := exampleValues()
			helper := talk.Helper(v)
			handlerAt(t, helper)
			socks := map[string]*keySock{}
			err := talk.Replay(v, func(on string, m keywire.Control) keywire.Reply {
				if socks[on] == nil {
					socks[on] = testSock(t)
				}
				reply, err := socks[on].Do(m)
				if err != nil {
					t.Fatalf("%s: %v", m.Op, err)
				}
				return reply
			})
			if err := errors.Join(err, helper.Done()); err != nil {
				t.Error(err)
			}
		})
	}
}

// answering is a helper that gives every line the same answer.
func answering(answer string) func(c net.Conn) {
	return func(c net.Conn) {
		defer c.Close()
		in := bufio.NewReader(c)
		for {
			if _, err := in.ReadString('\n'); err != nil {
				return
			}
			if _, err := io.WriteString(c, answer); err != nil {
				return
			}
		}
	}
}

func TestKeySocketRefusesWhatIsNoAnswer(t *testing.T) {
	const pass = "cdzpass_not_to_be_shown" //nolint:gosec // G101: made up
	for about, answer := range map[string]string{
		"no JSON":                  pass + "\n",
		"another type":             `{"ok":true,"pass":["` + pass + `"]}` + "\n",
		"nothing":                  "null\n",
		"a list":                   "[]\n",
		"two answers in one line":  `{"ok":true}{"ok":true}` + "\n",
		"a refusal without reason": `{"ok":false,"pass":"` + pass + `"}` + "\n",
		"a reason that is code":    `{"ok":false,"why":"\u001b[2J"}` + "\n",
		"a reason of many lines":   `{"ok":true,"why":"exit\nkey used 0 times"}` + "\n",
		"a long reason":            `{"ok":false,"why":"` + strings.Repeat("a", keyWhySize+1) + `"}` + "\n",
		"a line that is too long":  `{"ok":true,"pass":"` + strings.Repeat("a", keyLineSize) + `"}` + "\n",
	} {
		helperAt(t, answering(answer))
		k := testSock(t)
		reply, err := k.Do(keywire.Control{Op: "hello"})
		if !isUnavailable(err) || reply != (keywire.Reply{}) {
			t.Errorf("%s: %+v, %v", about, reply, err)
			continue
		}
		if strings.Contains(err.Error(), "cdzpass") {
			t.Errorf("%s: the error shows what came: %v", about, err)
		}
		if _, err := k.Raw().Write([]byte("x")); !errors.Is(err, net.ErrClosed) {
			t.Errorf("%s: the connection is still open: %v", about, err)
		}
		if _, again := k.Do(keywire.Control{Op: "hello"}); !errors.Is(again, err) {
			t.Errorf("%s: another message was sent: %v", about, again)
		}
	}
}

func TestKeySocketLineSize(t *testing.T) {
	const rest = len(`{"ok":true,"pass":""}`)
	helperAt(t, answering(`{"ok":true,"pass":"`+strings.Repeat("a", keyLineSize-rest)+`"}`+"\n"))
	if _, err := testSock(t).Do(keywire.Control{Op: "hello"}); err != nil {
		t.Errorf("the longest answer: %v", err)
	}
	sent := make(chan int, 1)
	helperAt(t, func(c net.Conn) {
		defer c.Close()
		line, _ := bufio.NewReader(c).ReadString('\n')
		sent <- len(line)
		_, _ = io.WriteString(c, `{"ok":true}`+"\n")
	})
	k := testSock(t)
	const around = len(`{"op":"ask","says_why":""}` + "\n")
	var e *kernel.Error
	if _, err := k.Do(keywire.Control{Op: "ask", SaysWhy: strings.Repeat("a", keyLineSize-around+1)}); !errors.As(err, &e) || e.Kind != kernel.KindInvalid {
		t.Errorf("a message that is too long: %v", err)
	}
	if _, err := k.Do(keywire.Control{Op: "ask", SaysWhy: strings.Repeat("a", keyLineSize-around)}); err != nil {
		t.Errorf("the longest message: %v", err)
	}
	if n := <-sent; n != keyLineSize {
		t.Errorf("the first message sent has %d bytes, want %d", n, keyLineSize)
	}
}

// Two messages at one time go one after the other; the race detector sees it
// when they don't.
func TestKeySocketSendsOneMessageAtATime(t *testing.T) {
	helperAt(t, answering(`{"ok":true}`+"\n"))
	k := testSock(t)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if reply, err := k.Do(keywire.Control{Op: "hello"}); err != nil || !reply.OK {
				t.Errorf("%+v, %v", reply, err)
			}
		})
	}
	all.Wait()
}

func TestKeySocketKeepsBytesBehindTheAnswer(t *testing.T) {
	got := make(chan string, 1)
	helperAt(t, func(c net.Conn) {
		defer c.Close()
		in := bufio.NewReader(c)
		_, _ = in.ReadString('\n')
		_, _ = io.WriteString(c, `{"ok":true}`+"\n\x00raw\nbytes") // in one piece
		rest, _ := io.ReadAll(in)
		got <- string(rest)
	})
	k := testSock(t)
	if reply, err := k.Do(keywire.Control{Op: "open", ID: "kr_a"}); err != nil || !reply.OK {
		t.Fatal(reply, err)
	}
	if _, err := k.Do(keywire.Control{Op: "hello"}); !isUnavailable(err) {
		t.Errorf("a message goes between the program's bytes: %v", err)
	}
	_, _ = io.WriteString(k.Raw(), "from the program")
	if err := closeWrite(k.Raw()); err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(k.Raw()); err != nil || string(b) != "\x00raw\nbytes" {
		t.Errorf("%q, %v", b, err)
	}
	if s := <-got; s != "from the program" {
		t.Errorf("the helper got %q", s)
	}
}

func TestKeySocketEndsWithItsCommand(t *testing.T) {
	asked, left := make(chan struct{}), make(chan error, 1)
	helperAt(t, func(c net.Conn) {
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(10 * time.Second)) // a mistake must not hang the test
		in := bufio.NewReader(c)
		_, _ = in.ReadString('\n')
		close(asked)
		_, err := in.ReadByte()
		left <- err
	})
	ctx, cancel := context.WithCancel(t.Context())
	k, err := (&App{}).keySocket(ctx)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		<-asked
		cancel()
	}()
	if _, err := k.Do(keywire.Control{Op: "wait", ID: "kr_a"}); !errors.Is(err, context.Canceled) {
		t.Errorf("a wait that was cut: %v", err)
	}
	if err := <-left; !errors.Is(err, io.EOF) { // the helper hears it, and ends the request
		t.Errorf("the connection is still open: %v", err)
	}
	if _, err := (&App{}).keySocket(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("a connection after the end: %v", err)
	}
}

func TestKeySocketWithoutAHelper(t *testing.T) {
	old := keySocketPath
	defer func() { keySocketPath = old }()
	for path, says := range map[string]string{"": "on this system", filepath.Join(t.TempDir(), "none"): "on this computer"} {
		keySocketPath = path
		if k, err := (&App{}).keySocket(t.Context()); !isUnavailable(err) || !strings.Contains(err.Error(), says) || k != nil {
			t.Errorf("%q: %v", path, err)
		}
	}
}

// A helper that says nothing is given up: soon, or after the longest a person
// has when it is about them.
func TestKeySocketGivesUp(t *testing.T) {
	for op, limit := range map[string]time.Duration{"hello": keyAnswerTime, "ask": keyAnswerTime, "open": keyAnswerTime, "end": keyAnswerTime, "wait": keyWaitTime} {
		synctest.Test(t, func(t *testing.T) {
			ours, theirs := net.Pipe()
			defer theirs.Close()
			go func() { _, _ = io.Copy(io.Discard, theirs) }()
			k := newKeySock(t.Context(), ours)
			began := time.Now()
			if _, err := k.Do(keywire.Control{Op: op}); !isUnavailable(err) || time.Since(began) != limit {
				t.Errorf("%s: %v after %s, want %s", op, err, time.Since(began), limit)
			}
		})
	}
}

func TestKeySocketLimitIsForOneAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ours, theirs := net.Pipe()
		k := newKeySock(t.Context(), ours)
		defer k.Raw().Close()
		go answering(`{"ok":true}` + "\n")(theirs)
		for range 3 {
			if _, err := k.Do(keywire.Control{Op: "open"}); err != nil && !isUnavailable(err) {
				t.Fatal(err)
			}
			time.Sleep(keyAnswerTime + time.Second) // of the test's own clock
		}
		go func() { _, _ = io.Copy(io.Discard, k.Raw()) }()
		if _, err := fmt.Fprintln(k.Raw(), "still here"); err != nil {
			t.Errorf("an answer's limit cuts what comes later: %v", err)
		}
	})
}

func FuzzKeyReply(f *testing.F) {
	for _, s := range []string{`{"ok":true}`, `{"ok":false,"why":"closed"}`, `null`, `{"ok":false}`, `{"ok":true,"why":"\u001b"}`, `{"ok":true,"uses":-1}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, line []byte) {
		r, ok := readKeyReply(line)
		if !ok && r != (keywire.Reply{}) {
			t.Fatalf("a part of a refused answer: %+v", r)
		}
		if ok && !r.OK && r.Why == "" {
			t.Fatal("a refusal without a reason")
		}
		for _, c := range []byte(r.Why) {
			if c != '_' && (c < 'a' || c > 'z') {
				t.Fatalf("a reason that is no word: %q", r.Why)
			}
		}
	})
}
