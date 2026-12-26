package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// queueListener hands out in-process net.Pipe connections, so Run's tests
// need no real listener, network or polling.
type queueListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newQueueListener() *queueListener {
	return &queueListener{conns: make(chan net.Conn, 4), closed: make(chan struct{})}
}

func (l *queueListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *queueListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *queueListener) Addr() net.Addr { return pipeAddr{} }

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "pipe" }

type pipeResult struct {
	resp chan *http.Response
	err  chan error
}

// startPipeRequest starts one GET over a new in-process pipe accepted by l.
func startPipeRequest(l *queueListener, path string) *pipeResult {
	client, server := net.Pipe()
	l.conns <- server
	result := &pipeResult{resp: make(chan *http.Response, 1), err: make(chan error, 1)}
	go func() {
		tr := &http.Transport{
			DialContext: func(context.Context, string, string) (net.Conn, error) { return client, nil },
			// Only one request uses this transport.
			DisableKeepAlives: true,
		}
		req, _ := http.NewRequest("GET", "http://pipe"+path, nil)
		resp, err := (&http.Client{Transport: tr, Timeout: 5 * time.Second}).Do(req)
		if err != nil {
			result.err <- err
			return
		}
		result.resp <- resp
	}()
	return result
}

func await(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s", what)
	}
}

func awaitResponse(t *testing.T, r *pipeResult, what string) *http.Response {
	t.Helper()
	select {
	case resp := <-r.resp:
		return resp
	case err := <-r.err:
		t.Fatalf("%s: %v", what, err)
	case <-time.After(2 * time.Second):
		t.Fatalf("%s response did not arrive", what)
	}
	return nil
}

func awaitRun(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not finish after the slow request drained")
	}
}

type shutdownSignals struct {
	srv                                *Server
	streamStarted, streamStopped       chan struct{}
	slowStarted, slowRelease, slowDone chan struct{}
	slowCanceled                       chan struct{}
	releaseOnce                        sync.Once
}

func newShutdownSignals(srv *Server) *shutdownSignals {
	return &shutdownSignals{
		srv: srv, streamStarted: make(chan struct{}), streamStopped: make(chan struct{}),
		slowStarted: make(chan struct{}), slowRelease: make(chan struct{}), slowDone: make(chan struct{}),
		slowCanceled: make(chan struct{}),
	}
}

func (x *shutdownSignals) release() {
	x.releaseOnce.Do(func() { close(x.slowRelease) })
}

func (x *shutdownSignals) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stream":
			ctx, stop := x.srv.api.StreamContext(r.Context())
			defer stop()
			w.WriteHeader(http.StatusOK)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			close(x.streamStarted)
			<-ctx.Done()
			close(x.streamStopped)
		case "/slow":
			stop := context.AfterFunc(r.Context(), func() { close(x.slowCanceled) })
			defer stop()
			close(x.slowStarted)
			<-x.slowRelease
			close(x.slowDone)
			w.WriteHeader(http.StatusOK)
		}
	})
}

// Graceful shutdown stops only open streams: an ordinary request in flight
// keeps its context and drains in the shutdown window.
func TestRunShutdownStopsStreamsAndDrainsRequests(t *testing.T) {
	s := newServer(t)
	l := newQueueListener()
	serving := make(chan struct{})
	s.serve = func(srv *http.Server, _ func()) error {
		close(serving)
		return srv.Serve(l)
	}
	sig := newShutdownSignals(s)
	t.Cleanup(func() {
		sig.release()
		l.Close()
	})
	s.handler = sig.handler()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- s.Run(ctx) }()
	await(t, serving, "server did not start serving")

	streamReq := startPipeRequest(l, "/stream")
	await(t, sig.streamStarted, "stream handler did not start")
	sresp := awaitResponse(t, streamReq, "stream")
	slowReq := startPipeRequest(l, "/slow")
	await(t, sig.slowStarted, "ordinary request handler did not start")

	cancel()
	await(t, sig.streamStopped, "shutdown did not end the open stream")
	sresp.Body.Close()
	select {
	case <-sig.slowCanceled:
		t.Fatal("shutdown cancelled an ordinary in-flight request")
	default:
	}
	select {
	case err := <-runDone:
		t.Fatalf("Run returned while an ordinary request was still in flight: %v", err)
	default:
	}

	sig.release()
	await(t, sig.slowDone, "ordinary request did not finish after release")
	awaitResponse(t, slowReq, "slow").Body.Close()
	awaitRun(t, runDone)
}

func TestLosingTheWriterWaitsForTheHandlerToReturn(t *testing.T) {
	s := newServer(t)
	lost := make(chan error, 1)
	s.writerLost = lost
	l := newQueueListener()
	s.serve = func(srv *http.Server, _ func()) error { return srv.Serve(l) }
	started, cancelled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	s.handler = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(cancelled)
		<-release
	})
	done := make(chan error, 1)
	go func() { done <- s.Run(t.Context()) }()
	startPipeRequest(l, "/slow")
	await(t, started, "request did not start")
	failure := errors.New("lost writer")
	lost <- failure
	await(t, cancelled, "request did not stop")
	select {
	case err := <-done:
		close(release)
		t.Fatalf("Run returned before handler cleanup: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if err := <-done; !errors.Is(err, failure) {
		t.Fatalf("Run: %v", err)
	}
}

func TestShutdownDeadlineCancelsTheRemainingRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newQueueListener()
		started, finished := make(chan struct{}), make(chan struct{})
		srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
			close(finished)
		})}
		defer srv.Close()
		go func() { _ = srv.Serve(l) }()
		startPipeRequest(l, "/slow")
		<-started
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := drainHTTP(ctx, srv); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("shutdown: %v", err)
		}
		synctest.Wait()
		select {
		case <-finished:
		default:
			t.Error("request still running after shutdown timed out")
		}
	})
}
