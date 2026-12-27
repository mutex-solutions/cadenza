// Closing HTTP connections cancels requests but does not wait for their
// handlers. They must leave before the server waits for mail or closes storage.

package app

import (
	"context"
	"errors"
	"net/http"
	"sync"
)

type requestDrain struct {
	mu      sync.RWMutex
	handler http.Handler
}

func (d *requestDrain) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.handler == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	d.handler.ServeHTTP(w, r)
}

// Taking the write lock waits for active requests and shuts out late ones.
func (d *requestDrain) wait() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.handler = nil
}

func drainHTTP(ctx context.Context, srv *http.Server) error {
	if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.Join(err, srv.Close())
	}
	return nil
}
