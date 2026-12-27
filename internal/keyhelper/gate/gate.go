package gate

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	kh "github.com/mutex-solutions/cadenza/internal/keyhelper"
)

const (
	passTime    = 10 * time.Second // to show the pass, from the first byte on
	headTime    = 10 * time.Second // to send a further request, once it began
	requestTime = 60 * time.Second // for one request, once it has its place
	sayTime     = 2 * time.Second  // to take a refusal
)

// Deps are what the gate works with.
type Deps struct {
	Swap  kh.Swapper
	Clock kh.Clock
	Dial  func(ctx context.Context, network, addr string) (net.Conn, error)
}

// Serve serves one connection of the program and closes it. It returns when
// nothing uses the key for it any more: with ErrEcho when a reply held the
// key, else with nil.
func Serve(ctx context.Context, client net.Conn, g *kh.Grant, d Deps) error {
	return serve(ctx, client, g, d, nil)
}

// serve trusts the service by roots, nil for the system's.
func serve(ctx context.Context, client net.Conn, g *kh.Grant, d Deps, roots *x509.CertPool) error {
	defer client.Close()
	at, err := url.Parse(g.Profile.Address)
	if err != nil || at.Scheme != "https" || at.Hostname() == "" || at.Port() == "" {
		return nil
	}
	if g.Use == nil || g.Permit == nil || g.Pass == "" || g.Key == nil || len(g.Leaf.Certificate) == 0 {
		return nil // no key was given yet
	}
	leave, ok := g.Use.Enter()
	if !ok {
		return nil
	}
	c := &conn{Deps: d, g: g, client: client, name: at.Hostname(), addr: at.Host, roots: roots}
	defer context.AfterFunc(ctx, c.cut)()
	late := time.AfterFunc(passTime, c.cut)
	c.showed = sync.OnceFunc(func() {
		late.Stop()
		leave()
	})
	defer c.showed()
	program := c.tunnel(ctx)
	if program == nil {
		return nil
	}
	return c.requests(ctx, program)
}

// conn is one connection of the program.
type conn struct {
	Deps
	g          *kh.Grant
	client     net.Conn
	name, addr string // the service, without and with its port
	roots      *x509.CertPool
	showed     func() // the pass was right, or the connection is over
}

// cut closes the connection under TLS. That interrupts every read and write
// at once; closing TLS itself could wait for a program that doesn't read.
func (c *conn) cut() { c.client.Close() }

// say refuses a request. Its connection ends after it, so what is left of the
// request is never read as another. When ctx is over the connection is being
// cut, and nothing more is said.
func (c *conn) say(ctx context.Context, w io.Writer, code int) {
	if ctx.Err() != nil {
		return
	}
	defer time.AfterFunc(sayTime, c.cut).Stop()
	fmt.Fprintf(w, "HTTP/1.1 %d %s\r\nConnection: close\r\nContent-Length: 0\r\n\r\n", code, http.StatusText(code))
}

// here is whether host names the service.
func (c *conn) here(host string) bool { return host == c.name || host == c.addr }

// early reads what the program sent ahead of the answer to its CONNECT.
type early struct {
	net.Conn
	r io.Reader
}

func (e early) Read(p []byte) (int, error) { return e.r.Read(p) }

// tunnel answers the program's CONNECT and speaks TLS as the service. Nil when
// the program wants anything else.
func (c *conn) tunnel(ctx context.Context) *tls.Conn {
	r := bufio.NewReader(c.client)
	q, err := readRequest(r)
	switch {
	case errors.Is(err, errRefused):
		c.say(ctx, c.client, http.StatusBadRequest)
		return nil
	case err != nil:
		return nil
	case q.Method != http.MethodConnect:
		c.say(ctx, c.client, http.StatusBadRequest)
		return nil
	case q.RequestURI != c.addr:
		c.say(ctx, c.client, http.StatusForbidden)
		return nil
	case !c.here(q.Host):
		c.say(ctx, c.client, http.StatusBadRequest)
		return nil
	}
	if _, err := io.WriteString(c.client, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return nil
	}
	program := tls.Server(early{c.client, r}, &tls.Config{
		MinVersion:             tls.VersionTLS12,
		NextProtos:             []string{"http/1.1"},
		SessionTicketsDisabled: true,
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			if hello.ServerName != c.name {
				return nil, errRefused
			}
			return &c.g.Leaf, nil
		},
	})
	if program.HandshakeContext(ctx) != nil {
		return nil
	}
	return program
}

// requests serves the program's requests one after the other.
func (c *conn) requests(ctx context.Context, program *tls.Conn) error {
	r := bufio.NewReader(program)
	stop := func() bool { return true } // the first request has what is left of passTime
	for {
		q, err := readRequest(r)
		stop()
		if err != nil && !errors.Is(err, errRefused) {
			return nil
		}
		fine := err == nil && c.here(q.Host) && slices.Contains(c.g.Profile.Methods, q.Method)
		if !fine {
			c.say(ctx, program, http.StatusBadRequest)
			return nil
		}
		// Waiting for the next request is also how the gate learns that the
		// program went away while this one runs. Only this reads r until it
		// ended.
		here, gone := context.WithCancel(ctx)
		next := make(chan error, 1)
		go func() {
			_, err := r.Peek(1)
			if err != nil {
				gone()
			}
			next <- err
		}()
		more, err := c.answer(here, program, q)
		if !more {
			c.cut()
		}
		nextErr := <-next
		gone()
		if !more || nextErr != nil {
			return err
		}
		stop = time.AfterFunc(headTime, c.cut).Stop
	}
}
