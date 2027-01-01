package smtpmail

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/pipenet"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// pipeMailer reaches the mail server serve is, in memory.
func pipeMailer(t *testing.T, url string, serve func(net.Conn)) *Mailer {
	t.Helper()
	l := pipenet.Listen()
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go serve(c)
		}
	}()
	m, err := New(Config{URL: url, From: "Cadenza <cadenza@example.com>", Dial: func(context.Context, string) (net.Conn, error) { return l.Dial() }})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// A mail server that has the message and never answers the goodbye holds up
// nobody: after a second the email counts as sent.
func TestASilentGoodbyeHoldsUpNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := pipeMailer(t, "smtp://localhost:25", func(c net.Conn) { serveUntil(c, "QUIT", "...") })
		before := time.Now()
		err := m.Send(t.Context(), account.Mail{To: "a@example.com", Subject: "s", Text: "t"})
		if took := time.Since(before); err != nil || took > time.Second {
			t.Errorf("sending took %v, %v", took, err)
		}
	})
}

// A mail server that refuses, defers or hangs up before it says what it offers
// says nothing about TLS: email isn't switched off until a restart.
func TestAMailServerThatIsAwayAtTheGreetingOffersNoLessTLS(t *testing.T) {
	for _, step := range []string{"greeting", "EHLO"} {
		for _, answer := range []string{"421 4.3.2 closing", ""} {
			synctest.Test(t, func(t *testing.T) {
				m := pipeMailer(t, "smtp://relay.example.com:25", func(c net.Conn) { serveUntil(c, step, answer) })
				err := m.Send(t.Context(), account.Mail{To: "a@example.com", Subject: "s", Text: "t"})
				if err == nil || errors.Is(err, ErrNoTLS) || !m.Enabled() {
					t.Errorf("%s answered %q: %v, email on: %v", step, answer, err, m.Enabled())
				}
			})
		}
	}
}

// serveUntil serves one connection as stopsAt does.
func serveUntil(c net.Conn, step, answer string) {
	defer c.Close()
	converse(c, step, answer)
	if answer == "..." {
		_, _ = io.Copy(io.Discard, c)
	}
}
