package permit_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/permit"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// lostConn is a connection whose network can go away without a word: what is
// written then arrives nowhere, and no error says so.
type lostConn struct {
	net.Conn
	lost *atomic.Bool
}

func (c lostConn) Write(p []byte) (int, error) {
	if c.lost.Load() {
		return len(p), nil
	}
	return c.Conn.Write(p)
}

// Another network, or a sleep, can leave a dead connection behind. Go's HTTP/2
// would go on using it, and a key that is allowed would stay paused.
func TestCheckAfterALostConnectionTakesANewOne(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"state":"waiting","result":""}`)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	var dials atomic.Int32
	first := &atomic.Bool{}
	hc := srv.Client()
	hc.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		if err != nil || dials.Add(1) > 1 {
			return c, err
		}
		return lostConn{c, first}, nil
	}
	id := keytest.NewIdentity(1)
	if _, err := id.Pair(keywire.Context{Server: srv.URL, Account: "o_1", Machine: "m_1"}); err != nil {
		t.Fatal(err)
	}
	relay := permit.New(id, hc)
	for range 2 {
		if _, err := relay.Check(t.Context(), "kr_1", 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	if n := dials.Load(); n != 1 {
		t.Errorf("%d connections for two answered checks", n)
	}
	first.Store(true)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if _, err := relay.Check(ctx, "kr_1", 0, 0); err == nil {
		t.Fatal("an answer over a lost connection")
	}
	if _, err := relay.Check(t.Context(), "kr_1", 0, 0); err != nil {
		t.Errorf("the network is back, but: %v", err)
	}
}

// A client without a transport of its own means Go's, which speaks HTTP/2 too.
// The one handed in stays as it is.
func TestCallsNeverUseHTTP2(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 1 {
			t.Errorf("asked over %s", r.Proto)
		}
		_, _ = io.WriteString(w, `{"state":"waiting","result":""}`)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	id := keytest.NewIdentity(1)
	if _, err := id.Pair(keywire.Context{Server: srv.URL, Account: "o_1", Machine: "m_1"}); err != nil {
		t.Fatal(err)
	}
	given := srv.Client().Transport.(*http.Transport)
	before := http.DefaultTransport
	defer func() { http.DefaultTransport = before }()
	http.DefaultTransport = given
	for name, hc := range map[string]*http.Client{"its own": {Transport: given}, "none": {}} {
		if _, err := permit.New(id, hc).Check(t.Context(), "kr_1", 0, 0); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if given.Protocols != nil || !given.ForceAttemptHTTP2 {
		t.Error("the caller's transport was changed")
	}
}
