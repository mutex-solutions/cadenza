package control

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// handler is a Handler made of two functions.
type handler struct {
	do   func(ctx context.Context, m keywire.Control) keywire.Reply
	open func(ctx context.Context, id string, c net.Conn) error
}

func (h handler) Do(ctx context.Context, m keywire.Control) keywire.Reply { return h.do(ctx, m) }
func (h handler) Open(ctx context.Context, id string, c net.Conn) error   { return h.open(ctx, id, c) }

func says(r keywire.Reply) func(context.Context, keywire.Control) keywire.Reply {
	return func(context.Context, keywire.Control) keywire.Reply { return r }
}

// program is the other end of a talk with h, in memory. ended closes when the
// talk is over.
func program(h handler) (c net.Conn, ended chan struct{}) {
	c, helper := net.Pipe()
	ended = make(chan struct{})
	go func() {
		defer close(ended)
		talk(context.Background(), helper, h)
	}()
	return c, ended
}

func write(t *testing.T, c net.Conn, s string) {
	t.Helper()
	if _, err := io.WriteString(c, s); err != nil {
		t.Fatalf("writing %.40q: %v", s, err)
	}
}

func readReply(t *testing.T, r *bufio.Reader) keywire.Reply {
	t.Helper()
	line, err := r.ReadBytes('\n')
	if err != nil {
		t.Fatalf("no reply: %v", err)
	}
	var out keywire.Reply
	if err := json.Unmarshal(line, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func isOver(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestClosingEndsTheRequestWhileItWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var asked context.Context
		waiting, cut := make(chan struct{}), make(chan struct{})
		c, ended := program(handler{do: func(ctx context.Context, m keywire.Control) keywire.Reply {
			if m.Op == "ask" {
				asked = ctx
				return keywire.Reply{OK: true}
			}
			if ctx != asked {
				t.Error("wait got another context than ask")
			}
			close(waiting)
			<-ctx.Done()
			close(cut)
			return keywire.Reply{}
		}})
		write(t, c, `{"op":"ask"}`+"\n")
		readReply(t, bufio.NewReader(c))
		write(t, c, `{"op":"wait"}`+"\n")
		<-waiting
		synctest.Wait()
		if isOver(cut) {
			t.Fatal("cut while the program was there")
		}
		c.Close()
		synctest.Wait()
		if !isOver(cut) || !isOver(ended) {
			t.Fatalf("the program is gone; the wait was cut: %v, the talk ended: %v", isOver(cut), isOver(ended))
		}
	})
}

func TestClosingEndsTheRequestBetweenAskAndWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var asked context.Context
		c, ended := program(handler{do: func(ctx context.Context, _ keywire.Control) keywire.Reply {
			asked = ctx
			return keywire.Reply{OK: true}
		}})
		write(t, c, `{"op":"ask"}`+"\n")
		readReply(t, bufio.NewReader(c))
		synctest.Wait()
		if asked.Err() != nil {
			t.Fatal("the request ended while the program was there")
		}
		c.Close()
		synctest.Wait()
		if asked.Err() == nil || !isOver(ended) {
			t.Fatal("the program is gone and its request lives")
		}
	})
}

// What is sent with the open, and right after it, reaches who opens it whole
// and in order, also when the answer to the open takes its time.
func TestOpenKeepsTheBytesBehindIt(t *testing.T) {
	const raw = "\x16\x03\x01\n\x00{\"op\":\"end\"}\n"
	for name, before := range map[string]string{"alone": "", "behind another message": `{"op":"hello"}` + "\n"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := make(chan string, 1)
				answer := make(chan struct{})
				c, ended := program(handler{
					do: func(_ context.Context, m keywire.Control) keywire.Reply {
						if m.Op == "open" {
							<-answer
						}
						return keywire.Reply{OK: true}
					},
					open: func(ctx context.Context, id string, c net.Conn) error {
						if id != "kr_1" || ctx.Err() != nil {
							t.Errorf("opened %q, %v", id, ctx.Err())
						}
						time.Sleep(time.Hour) // no time limit of a line is left on it
						b := make([]byte, 2*len(raw))
						_, err := io.ReadFull(c, b)
						got <- string(b)
						_, _ = io.WriteString(c, "back")
						return err
					},
				})
				in := bufio.NewReader(c)
				go func() { _, _ = io.WriteString(c, before+`{"op":"open","id":"kr_1"}`+"\n"+raw) }()
				if before != "" {
					readReply(t, in)
				}
				synctest.Wait()
				close(answer)
				if !readReply(t, in).OK {
					t.Fatal("not let in")
				}
				write(t, c, raw)
				if s := <-got; s != raw+raw {
					t.Errorf("got %q", s)
				}
				back := make([]byte, 4)
				if _, err := io.ReadFull(in, back); err != nil || string(back) != "back" {
					t.Errorf("the way back: %q, %v", back, err)
				}
				<-ended
			})
		})
	}
}

// More than the line's length arrives while the open is answered: nobody reads
// it, so it waits in the connection and is not lost.
func TestNobodyReadsWhileAnOpenIsAnswered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		answer := make(chan struct{})
		c, ended := program(handler{
			do:   func(context.Context, keywire.Control) keywire.Reply { <-answer; return keywire.Reply{OK: true} },
			open: func(_ context.Context, _ string, c net.Conn) error { return c.Close() },
		})
		write(t, c, `{"op":"open"}`+"\n")
		wrote := make(chan struct{})
		go func() { _, _ = c.Write([]byte("x")); close(wrote) }()
		synctest.Wait()
		if isOver(wrote) {
			t.Error("a raw byte was read before the open was answered")
		}
		close(answer)
		readReply(t, bufio.NewReader(c))
		<-ended
	})
}

func TestRefusedOpenOpensNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, ended := program(handler{
			do: says(keywire.Reply{Why: "closed"}),
			open: func(context.Context, string, net.Conn) error {
				t.Error("opened")
				return nil
			},
		})
		in := bufio.NewReader(c)
		for range 2 { // the connection goes on with lines
			write(t, c, `{"op":"open","id":"kr_1"}`+"\n")
			if r := readReply(t, in); r.OK || r.Why != "closed" {
				t.Errorf("got %+v", r)
			}
		}
		c.Close()
		<-ended
	})
}

func TestOnlyAnOpenIsOpened(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, ended := program(handler{do: says(keywire.Reply{OK: true}), open: func(context.Context, string, net.Conn) error {
			t.Error("opened")
			return nil
		}})
		write(t, c, `{"op":"wait","id":"kr_1"}`+"\n")
		readReply(t, bufio.NewReader(c))
		c.Close()
		<-ended
	})
}

func TestNoLineIsLongerThanItsLimit(t *testing.T) {
	line := func(size int) string {
		return `{"op":"hello","says_why":"` + strings.Repeat("a", size-len(`{"op":"hello","says_why":"`+`"}`+"\n")) + `"}` + "\n"
	}
	for name, c := range map[string]struct {
		first    int // how many bytes come before the rest
		send     string
		answered bool
	}{
		"as long as it may be":      {0, line(maxLine), true},
		"one byte longer":           {0, line(maxLine + 1), false},
		"one byte longer, in parts": {1, line(maxLine + 1), false},
		"without an end":            {0, strings.Repeat("a", maxLine), false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				asked := false
				p, ended := program(handler{do: func(_ context.Context, m keywire.Control) keywire.Reply { asked = true; return keywire.Reply{OK: true} }})
				begun := time.Now()
				go func() {
					_, _ = io.WriteString(p, c.send[:c.first])
					_, _ = io.WriteString(p, c.send[c.first:])
				}()
				_, err := bufio.NewReader(p).ReadBytes('\n')
				if (err == nil) != c.answered || asked != c.answered {
					t.Errorf("answered: %v, asked: %v, want %v", err == nil, asked, c.answered)
				}
				if took := time.Since(begun); took != 0 {
					t.Errorf("the time ended it, not the length: %v", took)
				}
				p.Close()
				<-ended
			})
		})
	}
}

// A program that floods while its message is answered could hide its own end.
func TestFloodWhileAnsweringEndsTheTalk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, ended := program(handler{do: func(ctx context.Context, _ keywire.Control) keywire.Reply { <-ctx.Done(); return keywire.Reply{} }})
		defer c.Close()
		write(t, c, `{"op":"wait"}`+"\n")
		write(t, c, strings.Repeat("\n", maxLine))
		synctest.Wait()
		if isOver(ended) {
			t.Fatal("ended within the limit")
		}
		write(t, c, "\n")
		synctest.Wait()
		if !isOver(ended) {
			t.Fatal("more than a line waits and the talk goes on")
		}
	})
}

func TestTooLongAnAnswerIsNotSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, ended := program(handler{do: says(keywire.Reply{Why: strings.Repeat("a", maxLine)})})
		write(t, c, `{"op":"hello"}`+"\n")
		if b, err := io.ReadAll(c); err != nil || len(b) != 0 {
			t.Errorf("got %d bytes, %v", len(b), err)
		}
		<-ended
	})
}

// The longest signed request, with the letters JSON makes longest, fits.
func TestTheLongestRequestFitsAnAnswer(t *testing.T) {
	c := keywire.Context{Server: "https://" + strings.Repeat("a", 250) + ".example", Account: "o_abcdefghijklmnopqrstuvwxyz", Machine: "m_abcdefghijklmnopqrstuvwxyz"}
	id := keytest.NewIdentity(1)
	profile := keywire.Profiles()[0]
	for _, letter := range []string{`"`, `\`, "<", "&", "é"} {
		words := strings.Repeat(letter, 200/len(letter))
		body, err := keywire.EncodeRequest(keywire.Request{V: 1, Kind: keywire.KindKey, ID: "kr_abcdefghijklmnopqrstuvwxyz", Server: c.Server, Account: c.Account, Machine: c.Machine,
			Helper: id.ID(), Profile: profile.Name, Address: profile.Address, Methods: profile.Methods, Fields: profile.Fields(), Asked: 1, Deadline: 601,
			Admin: keywire.AdminUnknown, Suite: keywire.Suite, Key: make([]byte, 1216), SaysAgent: words, SaysTask: words, SaysWhy: words})
		if err != nil {
			t.Fatal(err)
		}
		synctest.Test(t, func(t *testing.T) {
			p, ended := program(handler{do: says(keywire.Reply{OK: true, ID: "kr_abcdefghijklmnopqrstuvwxyz", Request: string(body), Sig: keywire.Base64(make([]byte, 64))})})
			write(t, p, `{"op":"ask"}`+"\n")
			if got := readReply(t, bufio.NewReader(p)); got.Request != string(body) {
				t.Errorf("%s: another request arrived", letter)
			}
			p.Close()
			<-ended
		})
	}
}

func TestTimeLimits(t *testing.T) {
	hello := handler{do: says(keywire.Reply{OK: true})}
	ends := func(t *testing.T, ended chan struct{}, after time.Duration) {
		t.Helper()
		time.Sleep(after - time.Millisecond)
		synctest.Wait()
		if isOver(ended) {
			t.Fatalf("ended before %v", after)
		}
		time.Sleep(2 * time.Millisecond)
		synctest.Wait()
		if !isOver(ended) {
			t.Fatalf("still there after %v", after)
		}
	}
	t.Run("a connection that says nothing", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			c, ended := program(hello)
			defer c.Close()
			ends(t, ended, firstWait)
		})
	})
	t.Run("a line that comes letter by letter", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			c, ended := program(hello)
			written := make(chan struct{})
			go func() {
				defer close(written)
				for {
					if _, err := c.Write([]byte("a")); err != nil {
						return
					}
					time.Sleep(time.Second)
				}
			}()
			ends(t, ended, lineWait)
			<-written
		})
	})
	t.Run("an answer nobody reads", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			c, ended := program(hello)
			defer c.Close()
			write(t, c, `{"op":"hello"}`+"\n")
			ends(t, ended, lineWait)
		})
	})
	t.Run("a program that runs for a day", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			c, ended := program(hello)
			in := bufio.NewReader(c)
			for range 2 {
				write(t, c, `{"op":"hello"}`+"\n")
				readReply(t, in)
				time.Sleep(24 * time.Hour)
			}
			if isOver(ended) {
				t.Error("cut while its program runs")
			}
			c.Close()
			<-ended
		})
	})
}

func TestLinesThatAreNoMessage(t *testing.T) {
	want := keywire.Control{Op: "a", ID: "b", Profile: "c", Server: "d", Account: "e", Machine: "f", SaysAgent: "g", SaysTask: "h", SaysWhy: "i"}
	line, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := message(line); err != nil || got != want {
		t.Errorf("every field: %+v, %v", got, err)
	}
	for _, line := range []string{
		"", "null", "[]", `"hello"`, "{}", `{"op":""}`, `{"op":null}`, `{"op":1}`, `{"id":"kr_1"}`, `{"OP":"hello"}`, `{"op":"hello","ID":"kr_1"}`,
		`{"op":"ask","profile":"npm","says_task":null}`,
		`["op","hello"]`, `{"op":"ask","says_task":"a","says_task":"b"}`, `{"op":"hello","op":"open"}`, `{"op":"ask","says_task":null,"says_task":"b"}`,
		`{"op":"hello","more":"x"}`, `{"op":"hello","id":["kr_1"]}`, `{"op":"hello"} {}`, `{"op":"hello"`, "{\"op\":\"hello\",\"says_why\":\"\xff\"}",
	} {
		if m, err := message([]byte(line)); err == nil {
			t.Errorf("%s passes as %+v", line, m)
		} else if err.Error() != "not a message" {
			t.Errorf("the error repeats the line: %v", err)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		c, ended := program(handler{do: func(context.Context, keywire.Control) keywire.Reply { t.Error("asked"); return keywire.Reply{} }})
		write(t, c, "GET / HTTP/1.1\n")
		if b, err := io.ReadAll(c); err != nil || len(b) != 0 {
			t.Errorf("answered %q, %v", b, err)
		}
		<-ended
	})
}

func FuzzMessage(f *testing.F) {
	for _, s := range []string{`{"op":"hello"}`, `{"op":"open","id":"kr_1"}`, `{"op":"ask","says_why":"\ud800"}`, `null`, `{"OP":"a"}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, line []byte) {
		m, err := message(line)
		if err != nil {
			if m != (keywire.Control{}) {
				t.Errorf("refused, and gave %+v", m)
			}
			return
		}
		if m.Op == "" {
			t.Error("a message without an op")
		}
		again, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if same, err := message(again); err != nil || same != m {
			t.Errorf("%+v, written again: %+v, %v", m, same, err)
		}
	})
}

// Whatever bytes come in whatever pieces: no panic, no answer without a
// message, and the talk ends when the other side does.
func FuzzTalk(f *testing.F) {
	f.Add([]byte("{\"op\":\"hello\"}\n{\"op\":\"open\"}\nraw"), byte(3))
	f.Add([]byte("{\"op\":\"wait\"}\n\n"), byte(200))
	f.Fuzz(func(t *testing.T, sent []byte, piece byte) {
		var opened []byte
		c, ended := program(handler{do: says(keywire.Reply{OK: true}), open: func(_ context.Context, _ string, c net.Conn) (err error) {
			opened, err = io.ReadAll(c)
			return err
		}})
		go func() { _, _ = io.Copy(io.Discard, c) }()
		for rest := sent; len(rest) > 0; {
			n := min(len(rest), int(piece)+1)
			if _, err := c.Write(rest[:n]); err != nil {
				break
			}
			rest = rest[n:]
		}
		c.Close()
		<-ended
		if !strings.HasSuffix(string(sent), string(opened)) {
			t.Errorf("sent %q, opened with %q", sent, opened)
		}
	})
}
