package httpapi

import (
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

var errGaveWay = errors.New("the import gave its place to another one")

// importUpload reads an account's export from the client. It may take as long
// as its bytes keep coming (connlimit), but it holds one of the server's few
// places for an import meanwhile. One that is slower than importMinRate over
// the whole, or that sent little for long, gives its place to an account that
// waits for one.
type importUpload struct {
	r    io.Reader
	rc   *http.ResponseController
	now  func() time.Time
	ends time.Time // when it counts as slow, whatever its speed

	mu     sync.Mutex
	read   int64
	waited time.Duration
	since  time.Time // when it began to wait for bytes; zero while it doesn't
	here   bool      // nothing is left to arrive
	gone   bool
}

func newImportUpload(w http.ResponseWriter, r io.Reader, declared int64) *importUpload {
	return &importUpload{r: r, rc: http.NewResponseController(w), now: time.Now, ends: time.Now().Add(importTimeout(declared))}
}

func (u *importUpload) Read(b []byte) (int, error) {
	if !u.wait() {
		return 0, errGaveWay
	}
	n, err := u.r.Read(b)
	return n, u.arrived(n, err)
}

func (u *importUpload) wait() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.since = u.now()
	return !u.gone
}

func (u *importUpload) arrived(n int, err error) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.waited += u.now().Sub(u.since)
	u.since = time.Time{}
	u.read += int64(n)
	if u.gone {
		return errGaveWay
	}
	u.here = u.here || err != nil
	return err
}

// GiveWay implements account.ImportUpload.
func (u *importUpload) GiveWay() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.here || u.gone || !u.slow() {
		return false
	}
	u.gone = true
	// A read that waits ends now; one that is about to wait ends with its next bytes.
	_ = u.rc.SetReadDeadline(time.Unix(1, 0))
	return true
}

func (u *importUpload) slow() bool {
	now := u.now()
	waited := u.waited
	if !u.since.IsZero() {
		waited += now.Sub(u.since)
	}
	return now.After(u.ends) || waited > pacedStall+time.Duration(u.read/pacedMinRate)*time.Second
}
