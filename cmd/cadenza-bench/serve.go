package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/bench/harness"
)

// serve keeps a made-up library up until Ctrl-C, for a browser to measure
// (client/e2e/src/perf/librarySize.ts). The first line it prints says where:
// the server, its password, and an address whose every GET gives the
// statements run since the last one.
func (e cmdEnv) serve(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(e.stderr)
	artifacts := fs.Int("artifacts", 2000, "artifacts in the library, a third of them the owner's own")
	engine := fs.String("engine", "sqlite", "sqlite or postgres (CADENZA_TEST_POSTGRES)")
	destructive := fs.Bool("destructive-db", false, "allow wiping the postgres database's public schema")
	keep := fs.String("dir", "", "keep the library in this folder, and use the one that is there")
	if fs.Parse(args) != nil {
		return exitUsage
	}
	engines, err := e.engines(*engine, *destructive)
	if err != nil {
		return e.fail(err)
	}
	cache, err := dataset.CacheDir(e.getenv)
	if err != nil {
		return e.fail(err)
	}
	dir := *keep
	if dir == "" {
		if dir, err = os.MkdirTemp("", "cadenza-bench-serve-"); err != nil {
			return e.fail(err)
		}
		defer os.RemoveAll(dir)
	} else if err := os.MkdirAll(dir, 0o700); err != nil {
		return e.fail(err)
	}
	env, err := harness.StartShown(e.ctx, engines[0], *artifacts, cache, dir)
	if err != nil {
		return e.fail(err)
	}
	defer env.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return e.fail(err)
	}
	env.Counter.StartTrace()
	seen := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		out := env.Counter.EndTrace()
		env.Counter.StartTrace()
		_ = json.NewEncoder(w).Encode(out)
	})}
	go func() { _ = seen.Serve(ln) }()
	defer seen.Close()
	where, err := json.Marshal(map[string]string{"url": env.URL, "password": dataset.Password, "statements": "http://" + ln.Addr().String()})
	if err != nil {
		return e.fail(err)
	}
	fmt.Fprintln(e.stdout, string(where))
	<-e.ctx.Done()
	return exitOK
}
