package smtpmail

import (
	"bufio"
	"context"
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
		say := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
		say("220 here")
		inMessage := false
		for in := bufio.NewScanner(c); in.Scan(); {
			said, _, _ := strings.Cut(in.Text(), " ")
			if inMessage && said != "." {
				continue
			}
			switch {
			case said == step && answer == "":
				return
			case said == step && answer == "...":
			case said == step:
				say(answer)
			case said == "EHLO":
				say("250-here\r\n250 AUTH PLAIN")
			case said == "AUTH":
				say("235 ok")
			case said == "DATA":
				say("354 go on")
			default:
				say("250 ok")
			}
			inMessage = said == "DATA" && step != "DATA"
		}
	}()
	return l.Addr().String()
}

// Only a final reply is a refusal: an admin who reads "refused the sign-in"
// changes a password, which was right if the server only hung.
func TestOnlyAFinalReplyIsARefusal(t *testing.T) {
	steps := map[string]string{"AUTH": "sign-in", "MAIL": "sender", "RCPT": "address", "DATA": "message", ".": "message"}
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
		}
	}
}
