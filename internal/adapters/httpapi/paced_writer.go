package httpapi

import (
	"errors"
	"net/http"
	"time"
)

// How slowly a client may read a download the server makes as it goes, such
// as an account's export, which keeps the account from being deleted meanwhile.
const (
	// pacedStall is the longest the client may take nothing at all, and the
	// waiting it may cost the server in all before its speed counts.
	pacedStall = time.Minute
	// pacedMinRate is the least a client reads over the whole download.
	pacedMinRate = 32 << 10 // bytes per second
)

var errReadsTooSlowly = errors.New("the client reads the download too slowly")

// pacedWriter ends a download whose client stops reading or reads slower than
// pacedMinRate. It counts only the time writes wait for the client, not the
// time the server needs to make the next part.
type pacedWriter struct {
	w       http.ResponseWriter
	rc      *http.ResponseController
	now     func() time.Time
	written int64
	waited  time.Duration
}

func newPacedWriter(w http.ResponseWriter) *pacedWriter {
	return &pacedWriter{w: w, rc: http.NewResponseController(w), now: time.Now}
}

func (p *pacedWriter) Write(b []byte) (int, error) {
	left := pacedStall + time.Duration(p.written/pacedMinRate)*time.Second - p.waited
	if left <= 0 {
		return 0, errReadsTooSlowly
	}
	if err := writeWithin(p.rc, min(left, pacedStall)); err != nil {
		return 0, err
	}
	start := p.now()
	n, err := p.w.Write(b)
	p.waited += p.now().Sub(start)
	p.written += int64(n)
	return n, err
}
