package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// runHealth asks the running server's /healthz on this machine, for
// container health checks (the image has no shell or curl). addr is the
// listen address, e.g. ":8080".
func runHealth(ctx context.Context, addr string) error {
	if addr == "" {
		return fmt.Errorf("health: no listen address; is the server running with this CADENZA_DATA_DIR?")
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("health: listen address %q: %w", addr, err)
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/healthz", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("health: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health: /healthz answered %s", resp.Status)
	}
	return nil
}
