package httpapi

import (
	"errors"
	"io"
	"net/http"
	"time"
)

var errSendsTooSlowly = errors.New("the client sends the upload too slowly")

// pacedReader ends an import's upload whose client stops sending or sends
// slower than pacedMinRate: it holds one of the server's few places for an
// import meanwhile. The whole upload also has no longer than importTimeout.
type pacedReader struct {
	r      io.Reader
	rc     *http.ResponseController
	now    func() time.Time
	ends   time.Time
	read   int64
	waited time.Duration
}

func newPacedReader(w http.ResponseWriter, r io.Reader, declared int64) *pacedReader {
	return &pacedReader{r: r, rc: http.NewResponseController(w), now: time.Now, ends: time.Now().Add(importTimeout(declared))}
}

func (p *pacedReader) Read(b []byte) (int, error) {
	left := pacedStall + time.Duration(p.read/pacedMinRate)*time.Second - p.waited
	if left <= 0 {
		return 0, errSendsTooSlowly
	}
	start := p.now()
	until := start.Add(min(left, pacedStall))
	if p.ends.Before(until) {
		until = p.ends
	}
	if err := p.within(until); err != nil {
		return 0, err
	}
	n, err := p.r.Read(b)
	p.waited += p.now().Sub(start)
	p.read += int64(n)
	if errors.Is(err, io.EOF) {
		// The server watches the connection while it imports: a deadline that
		// passed then would cancel the request.
		if err := p.within(time.Time{}); err != nil {
			return n, err
		}
	}
	return n, err
}

// within sets the deadline for reading. Test recorders can't set one.
func (p *pacedReader) within(t time.Time) error {
	if err := p.rc.SetReadDeadline(t); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}
