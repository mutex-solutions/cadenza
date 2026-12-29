package connlimit

import (
	"container/list"
	"net"
	"net/http"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
)

// maxWaiting is how many connections of one address may be open without a
// request: idle ones, and ones whose request hasn't fully arrived. A browser
// keeps up to six, so this is well over a hundred people behind one address,
// or a proxy in front of the server with all of its connections. The ones
// that serve a request aren't counted: event streams and long waits are
// meant to stay, and behind a proxy they all have its address.
const maxWaiting = 1000

// waiting knows the connections without a request by address, the longest
// waiting first. When an address has too many, the first is closed, never the
// new one: clients open an idle connection again by themselves.
type waiting struct {
	most int
	mu   sync.Mutex
	by   map[string]*list.List
	at   map[net.Conn]*list.Element
}

func (w *waiting) changed(c net.Conn, state http.ConnState) {
	key := address(c)
	w.mu.Lock()
	w.remove(key, c)
	var over net.Conn
	if state == http.StateNew || state == http.StateIdle {
		over = w.add(key, c)
	}
	w.mu.Unlock()
	if over != nil {
		_ = over.Close()
	}
}

func (w *waiting) remove(key string, c net.Conn) {
	e, ok := w.at[c]
	if !ok {
		return
	}
	delete(w.at, c)
	l := w.by[key]
	if l.Remove(e); l.Len() == 0 {
		delete(w.by, key)
	}
}

// add notes c and returns the connection to close for it, if any.
func (w *waiting) add(key string, c net.Conn) net.Conn {
	if w.by == nil {
		w.by, w.at = map[string]*list.List{}, map[net.Conn]*list.Element{}
	}
	l := w.by[key]
	if l == nil {
		l = list.New()
		w.by[key] = l
	}
	w.at[c] = l.PushBack(c)
	if l.Len() <= w.most {
		return nil
	}
	first, _ := l.Front().Value.(net.Conn)
	w.remove(key, first)
	return first
}

func address(c net.Conn) string {
	addr := c.RemoteAddr().String()
	if host, _, err := net.SplitHostPort(addr); err == nil {
		addr = host
	}
	return ipkey.Key(addr)
}
