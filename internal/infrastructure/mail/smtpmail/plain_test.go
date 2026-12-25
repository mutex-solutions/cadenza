package smtpmail

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// plainServer is an SMTP server on this computer that offers no TLS; it
// counts the messages it accepted.
func plainServer(t *testing.T) (addr string, accepted *int) {
	t.Helper()
	return plainServerWithGoodbye(t, "221 bye\r\n")
}

// plainServerWithGoodbye answers QUIT with bye and hangs up.
func plainServerWithGoodbye(t *testing.T, bye string) (addr string, accepted *int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	n := 0
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				w := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
				w("220 plain")
				inData := false
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimRight(line, "\r\n")
					switch {
					case inData && line == ".":
						inData = false
						n++
						w("250 queued")
					case inData:
					case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
						w("250-plain")
						w("250 8BITMIME")
					case line == "DATA":
						inData = true
						w("354 go on")
					case line == "QUIT":
						_, _ = c.Write([]byte(bye))
						return
					default:
						w("250 ok")
					}
				}
			}(c)
		}
	}()
	return ln.Addr().String(), &n
}

func mailerTo(t *testing.T, url, addr string) *Mailer {
	t.Helper()
	m, err := New(Config{URL: url, From: "Cadenza <cadenza@example.com>",
		Dial: func(ctx context.Context, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		}})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Plain smtp:// to a server on another computer that offers no TLS sends
// nothing and says so for good: email then counts as not set up, so
// the apps and /healthz report it instead of failing quietly. A server on
// this computer may be reached in plain text.
func TestPlainSMTPToAnotherComputerFailsLoudly(t *testing.T) {
	addr, accepted := plainServer(t)
	remote := mailerTo(t, "smtp://relay.example.com:25", addr)
	if !remote.Enabled() || remote.Problem() != nil {
		t.Fatal("nothing is known before the first send")
	}
	err := remote.Send(context.Background(), account.Mail{To: "a@example.com", Subject: "s", Text: "t"})
	if !errors.Is(err, ErrNoTLS) || remote.Enabled() || !errors.Is(remote.Problem(), ErrNoTLS) || *accepted != 0 {
		t.Fatalf("remote plain: %v, enabled %v, accepted %d", err, remote.Enabled(), *accepted)
	}
	local := mailerTo(t, "smtp://localhost:25", addr)
	if err := local.Send(context.Background(), account.Mail{To: "a@example.com", Subject: "s", Text: "t"}); err != nil || !local.Enabled() {
		t.Fatalf("local plain: %v", err)
	}
}

// Every message the mail server took and every attempt that failed is
// counted, for the operator's alert on a sudden rise.
func TestSendsAreCounted(t *testing.T) {
	addr, _ := plainServer(t)
	mail := account.Mail{To: "a@example.com", Subject: "s", Text: "t"}
	local := mailerTo(t, "smtp://localhost:25", addr)
	for range 2 {
		if err := local.Send(context.Background(), mail); err != nil {
			t.Fatal(err)
		}
	}
	if sent, failed := local.Sent(); sent != 2 || failed != 0 {
		t.Fatalf("local: %d sent, %d failed", sent, failed)
	}
	remote := mailerTo(t, "smtp://relay.example.com:25", addr)
	_ = remote.Send(context.Background(), mail)
	if sent, failed := remote.Sent(); sent != 0 || failed != 1 {
		t.Fatalf("remote: %d sent, %d failed", sent, failed)
	}
}

// A mail server that took the message and then hangs up, or complains, instead
// of saying goodbye has the message: it is sent, not failed.
func TestAMessageTheServerTookIsSentHoweverItSaysGoodbye(t *testing.T) {
	for _, bye := range []string{"", "421 too busy\r\n"} {
		addr, _ := plainServerWithGoodbye(t, bye)
		m := mailerTo(t, "smtp://localhost:25", addr)
		err := m.Send(context.Background(), account.Mail{To: "a@example.com", Subject: "s", Text: "t"})
		if sent, failed := m.Sent(); err != nil || sent != 1 || failed != 0 {
			t.Fatalf("goodbye %q: err %v, %d sent, %d failed", bye, err, sent, failed)
		}
	}
}
