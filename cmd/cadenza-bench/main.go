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
	exitError  = 3 // the suite could not run (no result was written)
)

func run(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: cadenza-bench gen|run|mcp|serve|compare|prune [flags]")
		return exitUsage
	}
	env := cmdEnv{ctx: ctx, stdout: stdout, stderr: stderr, getenv: getenv}
	switch args[0] {
	case "gen":
		return env.gen(args[1:])
	case "mcp":
		return env.mcp(args[1:])
	case "serve":
		return env.serve(args[1:])
	case "run":
		return env.run(args[1:])
	case "compare":
		return env.compare(args[1:])
	case "prune":
		return env.prune(args[1:])
	default:
		fmt.Fprintf(stderr, "unknown command %q; use gen, run, mcp, serve, compare or prune\n", args[0])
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

// fail reports an error that stopped the command before it had a result.
func (e cmdEnv) fail(err error) int {
	fmt.Fprintln(e.stderr, "cadenza-bench:", err)
	return exitError
}
