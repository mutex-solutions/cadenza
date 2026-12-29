// Command cadenza-web serves the web app on its own origin, apart from the
// API (split): the ghcr.io/mutex-solutions/cadenza-web image. It
// reads CADENZA_API_URL and the other settings in deploy/hosted/README.md
// when it starts. `cadenza-web pages <build-dir> <out-dir>` writes the same
// app, with the same settings, as static files for Cloudflare Pages.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/webapp"
	"github.com/mutex-solutions/cadenza/internal/pkg/connlimit"
)

// Version is set at build time with -ldflags "-X main.Version=…".
var Version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		fmt.Println("cadenza-web", Version)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "pages" {
		if err := pages(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "cadenza-web pages:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "cadenza-web:", err)
		os.Exit(1)
	}
}

// pages writes a web app build, ready for Cloudflare Pages, with the same
// settings the server reads: cadenza-web pages <build-dir> <out-dir>.
func pages(args []string) error {
	if len(args) != 2 {
		return errors.New("usage: cadenza-web pages <build-dir> <out-dir> (settings from CADENZA_API_URL and the rest, as for serving)")
	}
	cfg, err := webapp.LoadSiteConfig(os.Getenv)
	if err != nil {
		return err
	}
	if err := webapp.WritePages(cfg, os.DirFS(args[0]), args[1]); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "cadenza-web pages: wrote %s for API %s\n", args[1], cfg.APIURL)
	return nil
}

// newServer has no WriteTimeout: connlimit ends an answer nobody reads, and
// leaves a large file the time a slow network needs.
func newServer(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
}

// announce says where the web app listens, and a setting that keeps people out.
func announce(w io.Writer, cfg webapp.SiteConfig) {
	fmt.Fprintf(w, "cadenza-web %s listening on %s, API %s\n", Version, cfg.Addr, cfg.APIURL)
	if warning := cfg.Warning(); warning != "" {
		fmt.Fprintln(w, "cadenza-web: warning:", warning)
	}
}

func run() error {
	cfg, err := webapp.LoadSiteConfig(os.Getenv)
	if err != nil {
		return err
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", cmp.Or(cfg.Addr, ":http"))
	if err != nil {
		return err
	}
	srv := newServer(webapp.Site(cfg))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- connlimit.Serve(srv, ln) }()
	announce(os.Stderr, cfg)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
