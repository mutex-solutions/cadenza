package swap

import (
	"bytes"
	"io"
	"net/http"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

const (
	bufferSize = 32 << 10
	maxEmpty   = 100 // reads in a row that bring nothing
)

// searched is a reply's body that ends with ErrEcho where the key begins. The
// last bytes, one fewer than the key has, always wait until the bytes after
// them were searched too: so no part of a key that is found gets out.
type searched struct {
	resp  *http.Response
	body  io.ReadCloser
	grant *keyhelper.Grant
	size  int // of the key

	buf   []byte
	have  []byte // the part of buf that was searched and not read yet
	free  int    // how much of have may go out
	empty int
	err   error // stays once it is set

	mu      sync.Mutex // for closing, and for taking out the trailers
	closing bool
}

// Read gives only bytes that can't belong to the key.
func (s *searched) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for s.free == 0 {
		if s.err != nil {
			return 0, s.err
		}
		s.more()
	}
	n := copy(p, s.have[:s.free])
	s.have, s.free = s.have[n:], s.free-n
	return n, nil
}

// Close closes the service's body, which may read it on to its end: that fills
// the trailers, and the error may repeat what the service sent. It leaves the
// buffer alone, for a Read may still be running, and waits for none.
func (s *searched) Close() error {
	s.mu.Lock()
	s.closing = true // from here on the trailers are taken out below
	s.mu.Unlock()
	err := s.body.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resp.Trailer = nil
	if err != nil {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (s *searched) more() {
	held := copy(s.buf, s.have)
	n, err := s.body.Read(s.buf[held:])
	s.have = s.buf[:held+n]
	if n > 0 || err != nil {
		s.empty = 0
	} else if s.empty++; s.empty == maxEmpty {
		err = io.ErrNoProgress
	}
	key := keyOf(s.grant)
	switch {
	case len(key) != s.size: // wiped
		err = errNoKey
	case bytes.Contains(s.have, key):
		err = keyhelper.ErrEcho
	case err == nil:
		s.free = max(0, len(s.have)-(s.size-1))
	case err == io.EOF: // exactly: one that only wraps it broke off
		s.free = len(s.have)
	default: // its text may repeat what the service sent
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		return
	}
	s.err = err
	s.mu.Lock()
	if !s.closing {
		s.resp.Trailer = nil // reading the end of the body fills it
	}
	s.mu.Unlock()
	if s.free == 0 {
		clear(s.buf)
		s.have = nil
	}
}
