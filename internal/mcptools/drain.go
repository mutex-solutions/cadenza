package mcptools

import (
	"bytes"
	"encoding/json"
	"io"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// drainLimit bounds how long a closed stdin waits for answers: longer than
// the longest call (a wait of MaxWait), never forever.
const drainLimit = MaxWait + 15*time.Second

// Stdio is the stdio transport for `cadenza mcp`. When the client closes
// stdin right after its last request, the server still answers every
// request it read before it stops: the end of input is held back
// until each request id read has had its response written, or drainLimit
// passes.
func Stdio(in io.ReadCloser, out io.WriteCloser) mcp.Transport {
	p := &pending{ids: map[string]bool{}}
	p.cond = sync.NewCond(&p.mu)
	return &mcp.IOTransport{Reader: &drainReader{r: in, p: p}, Writer: &answerWriter{w: out, p: p}}
}

// pending is the request ids read and not yet answered.
type pending struct {
	mu   sync.Mutex
	cond *sync.Cond
	ids  map[string]bool
}

// frame is the part of a JSON-RPC message that says what it is.
type frame struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
}

// note records each complete line: requests (an id and a method) open an
// id; responses (an id, no method) close it.
func (p *pending) note(line []byte, request bool) {
	// Older clients send several requests on one line. The SDK also
	// writes their replies together, in a single array.
	line = bytes.TrimSpace(line)
	if len(line) > 0 && line[0] == '[' {
		var batch []frame
		if json.Unmarshal(line, &batch) == nil {
			for _, f := range batch {
				p.track(f, request)
			}
		}
		return
	}
	var f frame
	if json.Unmarshal(line, &f) == nil {
		p.track(f, request)
	}
}

func (p *pending) track(f frame, request bool) {
	if len(f.ID) == 0 || string(f.ID) == "null" {
		return
	}
	// Match string values, not the escapes a client chose. Keep the
	// quotes so a string id and a numeric id remain distinct.
	if f.ID[0] == '"' {
		var id string
		if json.Unmarshal(f.ID, &id) != nil {
			return
		}
		f.ID, _ = json.Marshal(id)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case request && f.Method != "":
		p.ids[string(f.ID)] = true
	case !request && f.Method == "":
		delete(p.ids, string(f.ID))
		p.cond.Broadcast()
	}
}

// drain waits until every request read was answered, or until limit.
func (p *pending) drain(limit time.Duration) {
	timer := time.AfterFunc(limit, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.ids = map[string]bool{}
		p.cond.Broadcast()
	})
	defer timer.Stop()
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.ids) > 0 {
		p.cond.Wait()
	}
}

// lines splits a stream into newline-ended lines across reads or writes.
type lines struct{ buf []byte }

func (l *lines) each(b []byte, fn func([]byte)) {
	l.buf = append(l.buf, b...)
	for {
		i := bytes.IndexByte(l.buf, '\n')
		if i < 0 {
			return
		}
		fn(l.buf[:i])
		l.buf = l.buf[i+1:]
	}
}

type drainReader struct {
	r io.ReadCloser
	p *pending
	l lines
}

func (d *drainReader) Read(b []byte) (int, error) {
	n, err := d.r.Read(b)
	d.l.each(b[:n], func(line []byte) { d.p.note(line, true) })
	if err == io.EOF && n > 0 {
		// Hand over the last bytes first, so their requests start; the
		// next read ends the input.
		return n, nil
	}
	if err == io.EOF {
		if len(bytes.TrimSpace(d.l.buf)) > 0 {
			d.p.note(d.l.buf, true)
			d.l.buf = nil
		}
		d.p.drain(drainLimit)
	}
	return n, err
}

func (d *drainReader) Close() error { return d.r.Close() }

type answerWriter struct {
	w  io.WriteCloser
	p  *pending
	mu sync.Mutex
	l  lines
}

func (a *answerWriter) Write(b []byte) (int, error) {
	n, err := a.w.Write(b)
	a.mu.Lock()
	a.l.each(b[:n], func(line []byte) { a.p.note(line, false) })
	a.mu.Unlock()
	return n, err
}

func (a *answerWriter) Close() error { return a.w.Close() }
