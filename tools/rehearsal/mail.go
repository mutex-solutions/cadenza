package main

import (
	"context"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net"
	"net/textproto"
	"regexp"
	"strings"
	"sync"
	"time"
)

// postbox takes the server's emails, for the sign-in codes in them.
type postbox struct {
	listener net.Listener
	mu       sync.Mutex
	mails    map[string][]string // by address, oldest first
}

func openPostbox(address string) (*postbox, error) {
	l, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	p := &postbox{listener: l, mails: map[string][]string{}}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return // closed
			}
			go p.receive(conn)
		}
	}()
	return p, nil
}

func (p *postbox) close() { _ = p.listener.Close() }

// receive speaks as much SMTP as the server needs.
func (p *postbox) receive(conn net.Conn) {
	defer conn.Close()
	c := textproto.NewConn(conn)
	_ = c.PrintfLine("220 rehearsal")
	var to []string
	for {
		line, err := c.ReadLine()
		if err != nil {
			return
		}
		verb, rest, _ := strings.Cut(strings.ToUpper(line), " ")
		answer := "250 ok"
		switch verb {
		case "RCPT":
			_, rest, _ = strings.Cut(rest, "<")
			address, _, _ := strings.Cut(rest, ">")
			to = append(to, strings.ToLower(address))
		case "DATA":
			_ = c.PrintfLine("354 go on")
			body, err := c.ReadDotBytes()
			if err != nil {
				return
			}
			p.keep(to, string(body))
			to = nil
		case "QUIT":
			_ = c.PrintfLine("221 bye")
			return
		}
		_ = c.PrintfLine("%s", answer)
	}
}

func (p *postbox) keep(to []string, mail string) {
	if _, body, ok := strings.Cut(mail, "\n\n"); ok {
		if b, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body))); err == nil {
			mail = string(b)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, a := range to {
		p.mails[a] = append(p.mails[a], mail)
	}
}

var (
	sixDigits  = regexp.MustCompile(`\b\d{6}\b`)
	inviteLink = regexp.MustCompile(`/invites/[A-Za-z0-9_-]{20,}`)
)

// code waits for the newest sign-in code sent to an address and takes it out.
func (p *postbox) code(ctx context.Context, address string) (string, error) {
	return p.find(ctx, address, sixDigits)
}

// find waits for an email to an address with these words and takes them out.
func (p *postbox) find(ctx context.Context, address string, words *regexp.Regexp) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for {
		p.mu.Lock()
		mails := p.mails[address]
		for i := len(mails) - 1; i >= 0; i-- {
			if code := words.FindString(mails[i]); code != "" {
				p.mails[address] = nil
				p.mu.Unlock()
				return code, nil
			}
		}
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("no such email was sent to %s", address)
		case <-time.After(poll):
		}
	}
}
