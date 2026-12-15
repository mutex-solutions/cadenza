package infrastructure

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A share host's address is whatever someone typed: the server reaches it
// only on a public address, unless a trial allows this computer's own.
func TestShareHostsMustBePublic(t *testing.T) {
	var hits atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer h.Close()
	conn := sharing.Conn{URL: h.URL, Key: "k"}
	if err := NewHostClient(Settings{Version: "test"}).Remove(context.Background(), conn, "c_1"); err == nil || hits.Load() != 0 {
		t.Fatalf("a share host on this computer was reached: %v", err)
	}
	if err := NewHostClient(Settings{Version: "test", ShareHostsLoopback: true}).Remove(context.Background(), conn, "c_1"); err != nil || hits.Load() != 1 {
		t.Fatalf("with the trial setting, a local host works: %v", err)
	}
}
