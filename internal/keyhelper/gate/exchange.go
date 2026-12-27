package gate

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	kh "github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// maxReply is the most bytes the body of one reply may have.
const maxReply = 32 << 20

// open is whether the key may be used now, under this very lease.
func (c *conn) open(work, lease context.Context) bool {
	return work.Err() == nil && lease.Err() == nil && c.g.Permit.Allowed() == nil &&
		c.Clock.Now().Before(c.g.Deadline) && c.Clock.Awake()-c.g.AskedAwake < c.g.Deadline.Sub(c.g.Asked)
}

// answer serves one request. more is whether the connection may have another.
func (c *conn) answer(ctx context.Context, program io.Writer, q *http.Request) (more bool, err error) {
	out, err := c.Swap.Outgoing(q, c.g)
	switch {
	case errors.Is(err, kh.ErrPass):
		c.say(ctx, program, http.StatusProxyAuthRequired)
		return false, nil
	case err != nil:
		c.say(ctx, program, http.StatusBadRequest)
		return false, nil
	}
	c.showed()
	lease, err := c.g.Permit.Lease()
	if err != nil || !c.open(ctx, lease) {
		c.say(ctx, program, http.StatusServiceUnavailable)
		return false, nil
	}
	// From here on the end of the lease, of the connection or of the time cuts
	// whatever runs. The deferred stops run before cancel, so an ordinary end
	// cuts nothing.
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(lease, cancel)() //nolint:contextcheck // the lease is a second context, beside the connection's
	defer context.AfterFunc(work, c.cut)()
	done, err := c.g.Use.Start(work, lease)
	if err != nil {
		if errors.Is(err, kh.ErrLimit) {
			c.say(work, program, http.StatusTooManyRequests)
		}
		return false, nil
	}
	status := 0
	defer func() { done(status) }()
	defer time.AfterFunc(requestTime, cancel).Stop()
	status, err = c.exchange(work, lease, program, out)
	return status != 0 && !q.Close, err
}

// exchange sends out to the service and the reply to the program. The status
// is 0 unless the program got the whole reply. The error is nil or ErrEcho.
func (c *conn) exchange(work, lease context.Context, program io.Writer, out *http.Request) (int, error) {
	if !c.open(work, lease) {
		c.say(work, program, http.StatusServiceUnavailable)
		return 0, nil
	}
	raw, err := c.Dial(work, "tcp", c.addr)
	if err != nil {
		c.say(work, program, http.StatusBadGateway)
		return 0, nil
	}
	defer raw.Close()
	defer context.AfterFunc(work, func() { raw.Close() })()
	service := tls.Client(raw, &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}, ServerName: c.name, RootCAs: c.roots})
	if service.HandshakeContext(work) != nil {
		c.say(work, program, http.StatusBadGateway)
		return 0, nil
	}
	if !c.open(work, lease) {
		c.say(work, program, http.StatusServiceUnavailable)
		return 0, nil
	}
	send := out.WithContext(work)
	send.Host, send.Close = c.name, true
	if send.Header == nil {
		send.Header = http.Header{}
	}
	if _, named := send.Header["User-Agent"]; !named {
		send.Header["User-Agent"] = nil // or Go names itself
	}
	if send.Write(service) != nil {
		c.say(work, program, http.StatusBadGateway)
		return 0, nil
	}
	resp, plain := readReply(bufio.NewReader(service), send)
	// A body reads on to its end when it is closed, so the connection goes first.
	defer func() {
		raw.Close()
		resp.Body.Close()
	}()
	return c.pass(work, program, resp, plain)
}

// readReply reads the head of the one reply. One that isn't plain is only to
// be searched. That goes for a head that can't be read too, as far as it came.
func readReply(r *bufio.Reader, q *http.Request) (_ *http.Response, plain bool) {
	head, err := readHead(r)
	var resp *http.Response
	if err == nil {
		resp, err = http.ReadResponse(bufio.NewReader(io.MultiReader(bytes.NewReader(head), r)), q)
	}
	_, rest, _ := bytes.Cut(head, []byte("\r\n"))
	header, plain := readHeader(rest)
	if err != nil {
		return &http.Response{Request: q, Header: http.Header{"Unread": {string(head)}}, Body: http.NoBody}, false
	}
	// Go takes lines out, such as every Connection line once one says "close",
	// and adds one. What is searched and dropped is what the service sent.
	resp.Header = header
	resp.Body = &limited{resp.Body, maxReply}
	return resp, plain
}

// pass hands the reply to the program, once it was searched. An interim reply
// is refused: the gate asks for none. The body of a refused reply is searched
// too, unless it is packed, for then the key can't be seen in it.
func (c *conn) pass(work context.Context, program io.Writer, resp *http.Response, plain bool) (int, error) {
	packed := slices.ContainsFunc(resp.Header.Values("Content-Encoding"), func(v string) bool { return !strings.EqualFold(v, "identity") })
	refused := !plain || packed || resp.StatusCode < 200 || resp.ProtoMajor != 1
	err := c.Swap.Incoming(resp, c.g)
	if err == nil && refused && !packed {
		_, err = io.Copy(io.Discard, resp.Body)
	}
	if err != nil || refused {
		c.say(work, program, http.StatusBadGateway)
		return 0, echo(err)
	}
	other := strings.Split(strings.Join(resp.Header.Values("Connection"), ","), ",")
	for _, name := range append(other, "Connection", "Keep-Alive", "Proxy-Authenticate", "Upgrade") {
		resp.Header.Del(strings.TrimSpace(name)) // they are about the other connection
	}
	// A new reply, so the service's reason text and trailers stay behind.
	reply := http.Response{StatusCode: resp.StatusCode, ProtoMajor: 1, ProtoMinor: 1, Request: resp.Request,
		Header: resp.Header, Body: resp.Body, ContentLength: resp.ContentLength}
	if reply.ContentLength < 0 {
		reply.TransferEncoding = []string{"chunked"}
	}
	w := &noted{Writer: program}
	b := bufio.NewWriterSize(w, 32<<10)
	err = reply.Write(b)
	if err == nil {
		err = b.Flush()
	}
	if err != nil {
		if !w.used {
			c.say(work, program, http.StatusBadGateway)
		}
		return 0, echo(err)
	}
	return resp.StatusCode, nil
}

// echo keeps ErrEcho and drops every other error with what it may say.
func echo(err error) error {
	if errors.Is(err, kh.ErrEcho) {
		return kh.ErrEcho
	}
	return nil
}

// noted knows whether anything was written.
type noted struct {
	io.Writer
	used bool
}

func (n *noted) Write(p []byte) (int, error) {
	n.used = true
	return n.Writer.Write(p)
}

// limited fails once more than left bytes came.
type limited struct {
	io.ReadCloser
	left int64
}

func (l *limited) Read(p []byte) (int, error) {
	if l.left < 0 {
		return 0, errRefused
	}
	if int64(len(p)) > l.left+1 {
		p = p[:l.left+1]
	}
	n, err := l.ReadCloser.Read(p)
	if l.left -= int64(n); l.left < 0 {
		return 0, errRefused
	}
	return n, err
}
