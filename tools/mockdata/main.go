// Command mockdata fills a Cadenza server with a mock world (worlds/*.json,
// described by schema.json) through the real API and the real CLI, so UI
// work and UI tests run against realistic content. See README.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

const usage = `mockdata: fill a Cadenza server with a mock world.

Usage:
  go run ./tools/mockdata serve [--world default] [--addr 127.0.0.1:18480] [--data DIR] [--ids FILE]
        start a throwaway server (temporary data unless --data), seed it, print the URL and the
        owner password, and keep serving until Ctrl-C
  go run ./tools/mockdata seed --server URL [--world default] [--password P] [--ids FILE] [--smtp-listen ADDR]
        seed a running server; a fresh one gets an owner with a new password (printed)
  go run ./tools/mockdata validate [world|file.json ...]
        check worlds against schema.json (all built-in worlds when none is named)
  go run ./tools/mockdata worlds
        list the built-in worlds

A world is a built-in name (` + "`worlds`" + `) or a path to a JSON file.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "mockdata:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stdout, usage)
		return nil
	}
	switch args[0] {
	case "serve":
		return cmdServe(ctx, args[1:], stdout, stderr)
	case "seed":
		return cmdSeed(ctx, args[1:], stdout, stderr)
	case "validate":
		return cmdValidate(args[1:], stdout)
	case "worlds":
		for _, n := range worldNames() {
			w, err := loadWorld(n)
			if err != nil {
				return err
			}
			fmt.Fprintf(stdout, "%-10s %s\n", n, w.Description)
		}
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	}
	return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
}

func cmdValidate(names []string, stdout io.Writer) error {
	if len(names) == 0 {
		names = worldNames()
	}
	var errs []error
	for _, n := range names {
		w, err := loadWorld(n)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		fmt.Fprintf(stdout, "%s: ok (%d artifacts, %d uploads, %d canvases)\n", n, len(expand(w.Artifacts)), len(w.Uploads), len(w.Canvases))
	}
	return errors.Join(errs...)
}

func cmdSeed(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	fs.SetOutput(stderr)
	server := fs.String("server", "", "the server's URL, e.g. http://127.0.0.1:18480")
	world := fs.String("world", "default", "a built-in world or a JSON file")
	password := fs.String("password", "", "the owner's password (default $CADENZA_OWNER_PASSWORD)")
	ids := fs.String("ids", "", "write the seeded ids (world key -> server id) to this JSON file")
	work := fs.String("work", "", "keep the machines' CLI configs here (default: a temporary folder)")
	smtpListen := fs.String("smtp-listen", "", "run a mail sink here (e.g. 127.0.0.1:2525) for members' sign-in codes; point the server's CADENZA_SMTP_URL at it")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *server == "" {
		return fmt.Errorf("seed needs --server")
	}
	w, err := loadWorld(*world)
	if err != nil {
		return err
	}
	opts := seedOptions{Server: *server, Password: ownerPassword(*password), Work: *work, Log: stderr}
	if *smtpListen != "" {
		sink, err := startSMTPSink(*smtpListen)
		if err != nil {
			return err
		}
		defer sink.close()
		opts.Mail = sink
	}
	if opts.Work == "" {
		dir, err := os.MkdirTemp("", "cadenza-mockdata-work-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		opts.Work = dir
	}
	res, err := seed(ctx, w, opts)
	if err != nil {
		return err
	}
	return report(stdout, res, *ids, "")
}

// ownerPassword is the flag's value, or else the environment's. The latter is
// no default of the flag, because the flag package prints defaults.
func ownerPassword(flag string) string {
	if flag != "" {
		return flag
	}
	return os.Getenv("CADENZA_OWNER_PASSWORD")
}

func cmdServe(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	world := fs.String("world", "default", "a built-in world or a JSON file")
	addr := fs.String("addr", "", "listen here (default: a free port on 127.0.0.1); 0.0.0.0:PORT reaches an emulator at 10.0.2.2")
	data := fs.String("data", "", "keep the server's data here (default: a temporary folder, removed on exit)")
	ids := fs.String("ids", "", "write the seeded ids and the owner password to this JSON file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	w, err := loadWorld(*world)
	if err != nil {
		return err
	}
	t, err := startThrowaway(ctx, serveOptions{Addr: *addr, Dir: *data, Log: stderr})
	if err != nil {
		return err
	}
	defer t.close()
	res, err := seed(ctx, w, seedOptions{Server: t.URL, Work: t.Dir, Mail: t.mail, Log: stderr})
	if err != nil {
		return err
	}
	if err := report(stdout, res, *ids, t.Dir); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Serving until Ctrl-C.")
	select {
	case <-ctx.Done():
	case err := <-t.done:
		t.done <- err // for close
		return err
	}
	return nil
}

// report prints where the seeded server is and how to sign in.
func report(w io.Writer, res *Result, ids, dir string) error {
	fmt.Fprintf(w, "\nCadenza mock server  %s\n", res.Server)
	if res.Password != "" {
		fmt.Fprintf(w, "Owner password       %s\n", res.Password)
	}
	if dir != "" {
		fmt.Fprintf(w, "Data folder          %s\n", dir)
	}
	fmt.Fprintf(w, "Seeded               %d machines, %d artifacts, %d questions, %d members\n",
		len(res.Machines), len(res.Artifacts), len(res.Questions), len(res.Members))
	if len(res.Skipped) > 0 {
		fmt.Fprintf(w, "Skipped              %s\n", strings.Join(res.Skipped, "\n                     "))
	}
	if ids != "" {
		if err := writeResult(ids, res); err != nil {
			return err
		}
		fmt.Fprintf(w, "Ids                  %s\n", ids)
	}
	return nil
}
