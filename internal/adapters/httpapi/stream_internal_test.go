package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

var errWrite = errors.New("client went away")

// streamWriter is a ResponseWriter for the event stream whose writes or
// write deadlines can fail. It records how many writes were attempted.
type streamWriter struct {
	header      http.Header
	writes      int
	failWrite   bool
	deadlineErr error // returned by SetWriteDeadline
	deadline    time.Time
}

func (w *streamWriter) Header() http.Header { return w.header }
func (w *streamWriter) WriteHeader(int)     {}
func (w *streamWriter) Flush()              {}
func (w *streamWriter) Write(b []byte) (int, error) {
	w.writes++
	if w.failWrite {
		return 0, errWrite
	}
	return len(b), nil
}

// deadlineWriter adds SetWriteDeadline, which http.ResponseController finds.
type deadlineWriter struct{ *streamWriter }

func (w deadlineWriter) SetWriteDeadline(t time.Time) error {
	w.deadline = t
	return w.deadlineErr
}

func TestExtendDeadline(t *testing.T) {
	// A writer without deadlines (a test recorder) is fine.
	if err := extendDeadline(http.NewResponseController(httptest.NewRecorder())); err != nil {
		t.Fatalf("no deadline support: want nil, got %v", err)
	}
	ok := deadlineWriter{&streamWriter{header: http.Header{}}}
	before := time.Now()
	if err := extendDeadline(http.NewResponseController(ok)); err != nil {
		t.Fatal(err)
	}
	if got := ok.deadline.Sub(before); got < 2*heartbeat || got > 2*heartbeat+time.Minute {
		t.Errorf("deadline %v ahead, want two heartbeats (%v)", got, 2*heartbeat)
	}
	broken := deadlineWriter{&streamWriter{header: http.Header{}, deadlineErr: errWrite}}
	if err := extendDeadline(http.NewResponseController(broken)); !errors.Is(err, errWrite) {
		t.Fatalf("want the deadline error, got %v", err)
	}
}

// streamAPI returns an API with an owner whose event log has at least two
// events, the owner's token and the sequence number of the first event.
func streamAPI(t *testing.T) (*API, *accessdomain.Principal, string, int64) {
	t.Helper()
	e := testkit.New(t)
	owner, tok := e.Owner(t)
	e.Machine(t, "vm0")
	e.Machine(t, "vm1")
	evs, err := e.Store.Events().ListEvents(context.Background(), owner, 0, 10)
	if err != nil || len(evs) < 2 {
		t.Fatalf("want two events to catch up on, got %d (%v)", len(evs), err)
	}
	a := New(Deps{Access: e.Access, Signin: e.Signin, Library: e.Library, Files: e.Files, Catalog: e.Catalog, Notify: e.Notify,
		Events: e.Store.Events(), Bus: e.Bus, Clock: kernel.SystemClock{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	return a, &accessdomain.Principal{Role: accessdomain.RoleOwner, Owner: owner}, tok, evs[0].Seq
}

// runStream runs the stream with a client that never disconnects; it must
// end on its own because of the failure.
func runStream(t *testing.T, a *API, p *accessdomain.Principal, token string, after int64, w http.ResponseWriter) {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/v1/events/stream?after="+strconv.FormatInt(after, 10), nil)
	r.Header.Set("Authorization", "Bearer "+token)
	done := make(chan error, 1)
	go func() { done <- a.stream(w, r, p) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("stream returned %v; it ends quietly", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the stream kept running after a failed write")
	}
}

func TestStreamStopsOnFailedIDWrite(t *testing.T) {
	a, p, tok, first := streamAPI(t)
	w := &streamWriter{header: http.Header{}, failWrite: true}
	runStream(t, a, p, tok, first, w)
	if w.writes != 1 {
		t.Errorf("writes = %d: after the id line failed, nothing more may be written", w.writes)
	}
}

func TestStreamStopsOnFailedDeadline(t *testing.T) {
	a, p, tok, first := streamAPI(t)
	w := deadlineWriter{&streamWriter{header: http.Header{}, deadlineErr: errWrite}}
	runStream(t, a, p, tok, first, w)
	if w.writes != 0 {
		t.Errorf("writes = %d: a write must not start without a deadline", w.writes)
	}
}
