package smtpmail

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// stopsAt is a mail server that takes every step but one. There it says
// answer, drops the line for "", or says nothing at all for "...".
func stopsAt(t *testing.T, step, answer string) (addr string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		converse(c, step, answer)
	}()
	return l.Addr().String()
}

// converse is stopsAt's side of one connection.
func converse(c net.Conn, step, answer string) {
	say := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
	usual := map[string]string{"greeting": "220 here", "EHLO": "250-here\r\n250 AUTH PLAIN", "AUTH": "235 ok", "DATA": "354 go on"}
	// at answers one step; false when the line drops there.
	at := func(said string) bool {
		ok, known := usual[said]
		switch {
		case said != step && known:
			say(ok)
		case said != step:
			say("250 ok")
		case answer != "" && answer != "...":
			say(answer)
		}
		return said != step || answer != ""
	}
	if !at("greeting") {
		return
	}
	inMessage := false
	for in := bufio.NewScanner(c); in.Scan(); {
		said, _, _ := strings.Cut(in.Text(), " ")
		if inMessage && said != "." {
			continue
		}
		if said == "HELO" {
			said = "EHLO" // What a client says when EHLO was refused.
		}
		if !at(said) {
			return
		}
		inMessage = said == "DATA" && step != "DATA"
	}
}

// Only a final reply is a refusal: an admin who reads "refused the sign-in"
// changes a password, which was right if the server only hung.
func TestOnlyAFinalReplyIsARefusal(t *testing.T) {
	steps := map[string]string{"greeting": "greeting", "EHLO": "greeting", "AUTH": "sign-in", "MAIL": "sender", "RCPT": "address", "DATA": "message", ".": "message"}
	for step, what := range steps {
		for answer, want := range map[string]string{
			"550 5.7.1 no":    "smtp: the mail server refused the " + what,
			"451 4.7.1 later": "smtp: the mail server asks to try again later (" + what + ")",
			"":                "smtp: the mail server didn't answer (" + what + ")",
			"...":             "smtp: the mail server didn't answer (" + what + ")",
		} {
			m := mailerTo(t, "smtp://user:made-up@localhost:25", stopsAt(t, step, answer))
			m.timeout = 300 * time.Millisecond
			err := m.Send(context.Background(), account.Mail{To: "a@example.com", Subject: "s", Text: "t"})
			if got, _ := Summary(err); got != want {
				t.Errorf("%s answered %q: %q, want %q", step, answer, got, want)
			}
			// Without an answer at the end the server may have the message.
			later := answer != "550 5.7.1 no" && (step != "." || answer == "451 4.7.1 later")
			if errors.Is(err, account.ErrTryLater) != later {
				t.Errorf("%s answered %q: %v, to be tried again: want %v", step, answer, err, later)
			}
		}
	}
}
