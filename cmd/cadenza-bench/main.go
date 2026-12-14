// Command cadenza-bench measures the Cadenza server (ADR-0018): it builds and
// caches a realistic library, runs the real server in process, times every
// action at p50/p95/p99 under load, checks server health, and compares a
// change against main.
//
//	cadenza-bench gen [-artifacts N]           build (or find) the cached data set
//	cadenza-bench run -tier quick -o run.json  measure; exits 1 on a budget or health failure
//	cadenza-bench compare -base 'b*.json' -head 'h*.json' [-md comment.md]
//	                                           judge head against base; exits 1 on a regression
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, os.Getenv)
	stop()
	os.Exit(code)
}

// Exit codes.
const (
	exitOK     = 0
	exitFailed = 1 // a budget, health check or comparison failed
	exitUsage  = 2
)

func run(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: cadenza-bench gen|run|compare [flags]")
		return exitUsage
	}
	env := cmdEnv{ctx: ctx, stdout: stdout, stderr: stderr, getenv: getenv}
	switch args[0] {
	case "gen":
		return env.gen(args[1:])
	case "run":
		return env.run(args[1:])
	case "compare":
		return env.compare(args[1:])
	default:
		fmt.Fprintf(stderr, "unknown command %q; use gen, run or compare\n", args[0])
		return exitUsage
	}
}

// cmdEnv is what every subcommand gets.
type cmdEnv struct {
	ctx    context.Context
	stdout io.Writer
	stderr io.Writer
	getenv func(string) string
}

func (e cmdEnv) fail(err error) int {
	fmt.Fprintln(e.stderr, "cadenza-bench:", err)
	return exitFailed
}
