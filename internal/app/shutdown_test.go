package app

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

// Graceful shutdown cancels streaming handlers (the event stream, long
// polls) through their request context, so they cannot hold the ten-second
// shutdown deadline.
func TestRunCancelsStreamingHandlersOnShutdown(t *testing.T) {
	s := newServer(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	s.cfg.Addr = addr

	started := make(chan struct{})
	stopped := make(chan struct{})
	s.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		close(started)
		<-r.Context().Done()
		close(stopped)
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()

	var res *http.Response
	for range 200 {
		res, err = http.Get("http://" + addr + "/stream")
		if err == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err != nil {
		cancel()
		t.Fatalf("connect to server: %v", err)
	}
	defer res.Body.Close()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("the streaming handler did not start")
	}

	began := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run waited for the streaming handler instead of cancelling it")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("the streaming handler was not cancelled")
	}
	if elapsed := time.Since(began); elapsed > 2*time.Second {
		t.Fatalf("shutdown took %v; streaming handlers were not cancelled promptly", elapsed)
	}
}
