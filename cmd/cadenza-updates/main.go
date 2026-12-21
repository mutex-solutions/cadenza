// Command cadenza-updates serves over-the-air updates of the phone app
// (Expo Updates protocol 1) from an S3-compatible bucket, and publishes and
// rolls them back: `cadenza-updates [serve]`, `cadenza-updates publish …`,
// `cadenza-updates rollback …`. Settings are the CADENZA_UPDATES_* variables
// (docs/maintainers/ota-updates.md).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mutex-solutions/cadenza/internal/updates"
	"github.com/mutex-solutions/cadenza/internal/updates/s3store"
)

// Version is set at build time with -ldflags "-X main.Version=…".
var Version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd, args := "serve", []string(nil)
	if len(os.Args) > 1 {
		cmd, args = os.Args[1], os.Args[2:]
	}
	env := updates.Env{Getenv: os.Getenv, OpenStore: openStore, Stdout: os.Stdout}
	var err error
	switch cmd {
	case "serve":
		err = serve(ctx)
	case "publish":
		err = updates.Publish(ctx, args, env)
	case "rollback":
		err = updates.Rollback(ctx, args, env)
	case "version", "--version":
		fmt.Println("cadenza-updates", Version)
	default:
		err = fmt.Errorf("unknown command %q; use serve, publish, rollback or version", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "cadenza-updates:", err)
		os.Exit(1)
	}
}

func openStore(c updates.BucketConfig) (updates.Store, error) {
	return s3store.New(s3store.Config{Endpoint: c.Endpoint, Region: c.Region, Bucket: c.Bucket, AccessKey: c.AccessKey, SecretKey: c.SecretKey})
}

func serve(ctx context.Context) error {
	cfg, err := updates.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	store, err := openStore(cfg.Bucket)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	srv := &http.Server{Addr: cfg.Addr, Handler: updates.NewServer(store, log).Handler(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 5 * time.Minute, IdleTimeout: 2 * time.Minute}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("cadenza-updates listening", "version", Version, "addr", cfg.Addr)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
