package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const addressHelp = `usage: cadenza-server address [--wait SECONDS]

Prints where to open the server: its addresses on this network, by name and
on this computer, the setup token while it has no owner, the line that pairs
a CLI and a QR code for the phone. It is what the server prints when it
starts, for a server running as a service. Run it on the server's computer
with the same settings as the server; install-server.sh runs it.

--wait is how long to wait for a server that is still starting (default 15).
A server that is not running yet gets its port now, so the addresses stay
the same when it starts.
`

// probeVersion asks the server on this computer for its version, so address
// knows it is running and whether it still waits for setup.
type probeVersion func(ctx context.Context, base string) (spec.Version, error)

// runAddress prints the startup banner for the server configured by cfg,
// waiting up to wait for one that is still starting.
func runAddress(ctx context.Context, cfg app.Config, args []string, stdout io.Writer, probe probeVersion) error {
	wait := 15 * time.Second
	switch {
	case len(args) == 0:
	case len(args) == 2 && args[0] == "--wait":
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 0 {
			return errors.New("--wait takes a number of seconds")
		}
		wait = time.Duration(n) * time.Second
	default:
		return errors.New("usage: cadenza-server address [--wait SECONDS]")
	}
	if _, port, err := net.SplitHostPort(cfg.Addr); err != nil || port == "" || port == "0" {
		return errors.New("no port: set CADENZA_ADDR, or start the server once")
	}
	base := "http://" + loopbackAddr(cfg.Addr)
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		v, err := probe(ctx, base)
		if err == nil {
			token := ""
			if v.SetupNeeded && !v.SetupByEmail {
				token = app.ReadSetupToken(cfg.DataDir)
			}
			app.PrintAddresses(stdout, cfg, token, true)
			return nil
		}
		select {
		case <-ctx.Done():
			app.PrintAddresses(stdout, cfg, "", false)
			return nil
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// httpVersion is probeVersion over HTTP.
func httpVersion(ctx context.Context, base string) (spec.Version, error) {
	var v spec.Version
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/v1/version", nil)
	if err != nil {
		return v, err
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return v, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return v, fmt.Errorf("the server answered %d", resp.StatusCode)
	}
	return v, json.NewDecoder(resp.Body).Decode(&v)
}
