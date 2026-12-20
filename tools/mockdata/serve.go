package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/mutex-solutions/cadenza/internal/app"
)

// throwaway is a real Cadenza server run in this process on a temporary data
// folder, with a mail sink for members' sign-in codes.
type throwaway struct {
	URL  string
	Dir  string
	mail *smtpSink
	stop context.CancelFunc
	done chan error
	keep bool
}

// serveOptions: where to listen and keep data. Empty Addr picks a free port
// on 127.0.0.1; empty Dir makes a temporary folder removed on stop.
type serveOptions struct {
	Addr string
	Dir  string
	Log  io.Writer
}

func startThrowaway(ctx context.Context, o serveOptions) (*throwaway, error) {
	t := &throwaway{Dir: o.Dir, keep: o.Dir != "", done: make(chan error, 1)}
	if t.Dir == "" {
		dir, err := os.MkdirTemp("", "cadenza-mockdata-")
		if err != nil {
			return nil, err
		}
		t.Dir = dir
	}
	addr, url, err := listenAddr(o.Addr)
	if err != nil {
		return nil, err
	}
	t.URL = url
	if t.mail, err = startSMTPSink("127.0.0.1:0"); err != nil {
		return nil, err
	}
	env := map[string]string{
		"CADENZA_ADDR": addr, "CADENZA_PUBLIC_URL": url, "CADENZA_DATA_DIR": filepath.Join(t.Dir, "data"),
		"CADENZA_SMTP_URL": t.mail.url(), "CADENZA_SMTP_FROM": "Cadenza <cadenza@mockdata.test>", "CADENZA_SIGNUP": "open",
		// The world's share host is this server, on a loopback address.
		"CADENZA_SHARE_HOSTS_LOOPBACK": "1", "CADENZA_DISCOVERY": "off",
	}
	cfg, err := app.LoadConfig(func(k string) string { return env[k] })
	if err != nil {
		return nil, err
	}
	logOut := o.Log
	if logOut == nil {
		logOut = io.Discard
	}
	srvCtx, stop := context.WithCancel(ctx)
	t.stop = stop
	s, err := app.New(srvCtx, cfg, "mockdata", slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: slog.LevelError})))
	if err != nil {
		stop()
		return nil, err
	}
	go func() {
		err := s.Run(srvCtx)
		_ = s.Close()
		t.done <- err
	}()
	if err := waitHealthy(ctx, url, t.done); err != nil {
		t.close()
		return nil, err
	}
	return t, nil
}

// listenAddr is the address to listen on and the URL that reaches it.
func listenAddr(addr string) (string, string, error) {
	if addr == "" {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", "", err
		}
		addr = ln.Addr().String()
		_ = ln.Close()
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", "", fmt.Errorf("--addr %q: %w", addr, err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return addr, "http://" + net.JoinHostPort(host, port), nil
}

func waitHealthy(ctx context.Context, url string, done chan error) error {
	client := &http.Client{Timeout: time.Second}
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(30 * time.Second)
	for {
		if res, err := client.Get(url + "/healthz"); err == nil { //nolint:noctx // a local health probe
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case err := <-done:
			return fmt.Errorf("the server stopped: %w", err)
		case <-deadline:
			return fmt.Errorf("%s/healthz did not answer in 30 s", url)
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// close stops the server and the mail sink and removes a temporary data folder.
func (t *throwaway) close() {
	t.stop()
	select {
	case err := <-t.done:
		_ = err // the server's own result; it is closing either way
	case <-time.After(15 * time.Second):
	}
	_ = t.mail.close()
	if !t.keep {
		_ = os.RemoveAll(t.Dir)
	}
}
