package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// opOpen is the message after which a connection carries raw bytes.
const opOpen = "open"

// errLine is a line that is no message. Its words are not repeated.
var errLine = errors.New("not a message")

// talk answers one connection until it closes, breaks a rule or is handed
// over. Every message on it gets the same context, which ends with it.
func talk(ctx context.Context, c net.Conn, h keyhelper.Handler) {
	defer c.Close()
	ctx, gone := context.WithCancel(ctx)
	defer gone()
	defer context.AfterFunc(ctx, func() { _ = c.Close() })()

	p := &peer{Conn: c}
	for wait := firstWait; ; wait = 0 {
		line, err := p.line(wait)
		if err != nil {
			return
		}
		m, err := message(line)
		if err != nil {
			return
		}
		if m.Op == opOpen {
			// Nobody reads now: the next byte belongs to what is opened.
			reply := h.Do(ctx, m)
			if p.answer(reply) != nil {
				return
			}
			if reply.OK {
				_ = h.Open(ctx, m.ID, p) // the handler knows why it ended
				return
			}
			continue
		}
		stop := p.watch(gone)
		reply := h.Do(ctx, m)
		if !stop() || p.answer(reply) != nil {
			return
		}
	}
}

// peer is a connection and what was read of it but not used yet. It is read by
// one goroutine at a time.
type peer struct {
	net.Conn
	ahead []byte
}

// Read gives first what was read ahead.
func (p *peer) Read(b []byte) (int, error) {
	if len(p.ahead) == 0 {
		return p.Conn.Read(b)
	}
	n := copy(b, p.ahead)
	p.ahead = p.ahead[n:]
	return n, nil
}

// more reads once and keeps what came.
func (p *peer) more() error {
	var b [maxLine]byte
	n, err := p.Conn.Read(b[:])
	p.ahead = append(p.ahead, b[:n]...)
	return err
}

// line is the next line, without its line break. It may take wait to begin, or
// for ever when that is 0.
func (p *peer) line(wait time.Duration) ([]byte, error) {
	var until time.Time
	if wait > 0 {
		until = time.Now().Add(wait)
	}
	if err := p.SetReadDeadline(until); err != nil {
		return nil, err
	}
	for begun := false; ; {
		if end := bytes.IndexByte(p.ahead[:min(len(p.ahead), maxLine)], '\n'); end >= 0 {
			line := p.ahead[:end]
			p.ahead = p.ahead[end+1:]
			return line, p.SetReadDeadline(time.Time{})
		}
		if len(p.ahead) >= maxLine {
			return nil, errLine
		}
		if len(p.ahead) > 0 && !begun {
			begun = true
			if err := p.SetReadDeadline(time.Now().Add(lineWait)); err != nil {
				return nil, err
			}
		}
		if err := p.more(); err != nil {
			return nil, err
		}
	}
}

// watch calls gone as soon as the other side closes the connection, or sends
// more than a line while its message is answered. stop ends the watch and says
// whether the other side is still there. What came meanwhile is kept.
func (p *peer) watch(gone func()) (stop func() bool) {
	there := make(chan bool, 1)
	go func() {
		for len(p.ahead) <= maxLine {
			if err := p.more(); isTimeout(err) { // only stop sets a time
				there <- true
				return
			} else if err != nil {
				break
			}
		}
		gone()
		there <- false
	}()
	return func() bool {
		_ = p.SetReadDeadline(time.Unix(1, 0)) // wakes the read; one that is closed is awake
		return <-there                         // the next line sets a time of its own
	}
}

func isTimeout(err error) bool {
	var e net.Error
	return errors.As(err, &e) && e.Timeout()
}

// answer writes one line. An answer that is too long is not sent at all.
func (p *peer) answer(r keywire.Reply) error {
	out, err := json.Marshal(r) //nolint:gosec // G117: the pass goes to the program that asked for it
	if err != nil {
		return err
	}
	if len(out) >= maxLine {
		return errLine
	}
	if err := p.SetWriteDeadline(time.Now().Add(lineWait)); err != nil {
		return err
	}
	if _, err := p.Write(append(out, '\n')); err != nil {
		return err
	}
	return p.SetWriteDeadline(time.Time{})
}

// message reads a line strictly: an object of the known fields, spelled as
// they are, each a text and there once, and an op.
func message(line []byte) (keywire.Control, error) {
	var m keywire.Control
	if !utf8.Valid(line) || !json.Valid(line) {
		return m, errLine
	}
	into := map[string]*string{
		"op": &m.Op, "id": &m.ID, "profile": &m.Profile, "server": &m.Server, "account": &m.Account, "machine": &m.Machine,
		"says_agent": &m.SaysAgent, "says_task": &m.SaysTask, "says_why": &m.SaysWhy,
	}
	in := json.NewDecoder(bytes.NewReader(line))
	if start, _ := in.Token(); start != json.Delim('{') {
		return m, errLine
	}
	for in.More() {
		name, _ := in.Token() // valid JSON: a name, then its value
		value, _ := in.Token()
		key, _ := name.(string)
		text, isText := value.(string) // null is none, and neither is a list
		field, known := into[key]
		if !isText || !known {
			return keywire.Control{}, errLine
		}
		*field = text
		delete(into, key) // a second one would replace the first unseen
	}
	if m.Op == "" {
		return keywire.Control{}, errLine
	}
	return m, nil
}
