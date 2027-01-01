// Package mailserver is a mail server in memory that fails as a test says.
// It works with testing/synctest: hours of trying again take no time.
package mailserver

import (
	"bufio"
	"context"
	"net"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/mail/smtpmail"
)

// What a mail server does with an email, besides a reply such as "451 later".
const (
	Takes = ""
	// Away refuses the connection.
	Away = "away"
	// Cuts drops the line before the message.
	Cuts = "cuts"
	// Loses takes the whole message and drops the line instead of saying so.
	Loses = "loses"
)

// Server keeps what reached it.
type Server struct {
	// does says what becomes of the nth connection, from 1.
	does  func(n int) string
	mu    sync.Mutex
	n     int
	taken []string
}

// New returns a server that does what does says with each connection, and the
// mailer that reaches it.
func New(t *testing.T, does func(n int) string) (*Server, *smtpmail.Mailer) {
	t.Helper()
	s := &Server{does: does}
	m, err := smtpmail.New(smtpmail.Config{URL: "smtp://localhost:25", From: "Cadenza <cadenza@example.com>", Dial: s.dial})
	if err != nil {
		t.Fatal(err)
	}
	return s, m
}

// Taken are the subjects of the emails it took, in order.
func (s *Server) Taken() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.taken...)
}

// Tries counts the connections to it.
func (s *Server) Tries() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}

func (s *Server) dial(context.Context, string) (net.Conn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.n++
	does := s.does(s.n)
	if does == Away {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	}
	client, server := net.Pipe()
	go s.serve(server, does)
	return client, nil
}

func (s *Server) serve(c net.Conn, does string) {
	defer c.Close()
	say := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
	say("220 here")
	subject, inMessage := "", false
	for in := bufio.NewScanner(c); in.Scan(); {
		line := in.Text()
		verb, _, _ := strings.Cut(line, " ")
		switch {
		case inMessage && line != ".":
			if words, ok := strings.CutPrefix(line, "Subject: "); ok {
				subject = words
			}
		case inMessage:
			inMessage = false
			s.mu.Lock()
			s.taken = append(s.taken, subject)
			s.mu.Unlock()
			if does == Loses {
				return
			}
			say("250 kept")
		case verb == "RCPT" && does == Cuts:
			return
		case verb == "RCPT" && does != Takes && does != Loses:
			say(does)
		case verb == "DATA":
			inMessage = true
			say("354 go on")
		case verb == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}
