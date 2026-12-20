package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"
)

// smtpSink is a minimal SMTP server on this computer that keeps every email,
// so members can sign up with the codes it catches. The server sends plain
// SMTP only to a relay on the same computer.
type smtpSink struct {
	ln   net.Listener
	mu   sync.Mutex
	mail []sentMail
}

type sentMail struct {
	to   []string
	data string
}

func startSMTPSink(addr string) (*smtpSink, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	s := &smtpSink{ln: ln}
	go s.accept()
	return s, nil
}

// url is the CADENZA_SMTP_URL that reaches the sink.
func (s *smtpSink) url() string { return "smtp://" + s.ln.Addr().String() }

func (s *smtpSink) close() error { return s.ln.Close() }

func (s *smtpSink) accept() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.serve(c)
	}
}

// serve speaks just enough SMTP for one client: every command is accepted.
func (s *smtpSink) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	say := func(line string) { _, _ = fmt.Fprintf(c, "%s\r\n", line) }
	say("220 mockdata ready")
	var to []string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		switch cmd := strings.ToUpper(line[:min(4, len(line))]); cmd {
		case "EHLO", "HELO":
			say("250 mockdata")
		case "RCPT":
			if i, j := strings.Index(line, "<"), strings.Index(line, ">"); i >= 0 && j > i {
				to = append(to, strings.ToLower(line[i+1:j]))
			}
			say("250 ok")
		case "DATA":
			say("354 end with .")
			s.keep(to, readData(r))
			to = nil
			say("250 queued")
		case "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func readData(r *bufio.Reader) string {
	var b strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return b.String()
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "." {
			return b.String()
		}
		b.WriteString(strings.TrimPrefix(line, "."))
		b.WriteByte('\n')
	}
}

func (s *smtpSink) keep(to []string, data string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mail = append(s.mail, sentMail{to: to, data: data})
}

var sixDigits = regexp.MustCompile(`\b(\d{6})\b`)

// codeFor is the newest 6-digit code sent to address, waiting up to 15 s
// (the server sends from an outbox).
func (s *smtpSink) codeFor(ctx context.Context, address string) (string, error) {
	want := strings.ToLower(address)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(15 * time.Second)
	for {
		if code := s.latestCode(want); code != "" {
			return code, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-deadline:
			return "", fmt.Errorf("no sign-in code was emailed to %s", address)
		case <-tick.C:
		}
	}
}

func (s *smtpSink) latestCode(want string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.mail) - 1; i >= 0; i-- {
		m := s.mail[i]
		for _, t := range m.to {
			if t != want {
				continue
			}
			body := strings.ReplaceAll(m.data, "=\n", "")
			if h := strings.Index(body, "\n\n"); h >= 0 {
				body = body[h:] // past the headers, whose ids can have six digits
			}
			if c := sixDigits.FindStringSubmatch(body); c != nil {
				s.mail = append(s.mail[:i], s.mail[i+1:]...) // each code once
				return c[1]
			}
		}
	}
	return ""
}
