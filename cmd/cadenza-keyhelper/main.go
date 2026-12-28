// Command cadenza-keyhelper keeps the keys that agents' programs may use,
// under an account of its own. This package only connects its parts; what they
// do stands in internal/keyhelper. No release has it yet.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/adminfacts"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/lifecycle"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/pairing"
)

func main() {
	// The first signal ends it in order, a second one at once. Only a SIGQUIT
	// is never left to Go: it would print the processor's registers, and a key
	// may be in them.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	context.AfterFunc(ctx, stop)
	signal.Notify(make(chan os.Signal, 1), syscall.SIGQUIT) // stays when stop gives the others back
	os.Exit(run(ctx, commandsOf(thisSystem()), os.Args[1:], os.Stdout, os.Stderr))
}

// commands are what the subcommands do.
type commands struct {
	serve   func(ctx context.Context) error
	recheck func() error
	allow   func(user string) error
	reset   func() error
	remove  func(ctx context.Context) error
	words   func() (user string, words [8]string, err error)
}

func commandsOf(s system) commands {
	return commands{
		serve:   func(ctx context.Context) error { return serve(ctx, s) },
		recheck: adminfacts.Write,
		allow:   lifecycle.Allow,
		reset:   lifecycle.Reset,
		remove:  lifecycle.Remove,
		words:   func() (string, [8]string, error) { return pairing.Words(s.state) },
	}
}

// run runs one subcommand: 0 when it is done, 1 when it failed, 2 when it
// isn't called like that.
func run(ctx context.Context, c commands, args []string, out, errs io.Writer) int {
	known := []string{keyhelper.CommandServe, keyhelper.CommandRecheck, keyhelper.CommandAllow, keyhelper.CommandReset, keyhelper.CommandRemove, keyhelper.CommandWords}
	takes := 1
	if len(args) > 0 && args[0] == keyhelper.CommandAllow {
		takes = 2 // the user
	}
	if len(args) != takes || !slices.Contains(known, args[0]) {
		fmt.Fprintln(errs, "usage: cadenza-keyhelper serve | recheck | allow <user> | reset | remove | words")
		return 2
	}
	if err := c.do(ctx, args, out); err != nil {
		fmt.Fprintf(errs, "cadenza-keyhelper %s: %v\n", args[0], err)
		return 1
	}
	return 0
}

func (c commands) do(ctx context.Context, args []string, out io.Writer) error {
	switch args[0] {
	case keyhelper.CommandServe:
		return c.serve(ctx)
	case keyhelper.CommandRecheck:
		return c.recheck()
	case keyhelper.CommandAllow:
		return c.allowUser(args[1], out)
	case keyhelper.CommandReset:
		if err := c.reset(); err != nil {
			return err
		}
		return say(out, "The helper is a new one now. Pair it again: cadenza key pair")
	case keyhelper.CommandRemove:
		if err := c.remove(ctx); err != nil {
			return err
		}
		return say(out, "The helper is removed from this computer.")
	default:
		return c.showWords(out)
	}
}

func (c commands) allowUser(name string, out io.Writer) error {
	if err := c.pairedForAnother(name); err != nil {
		return err // before anything is changed or stopped
	}
	if err := c.allow(name); err != nil {
		return err
	}
	if err := c.pairedForAnother(name); err != nil {
		return err // it was paired meanwhile
	}
	return say(out, "Programs of "+name+" may ask the helper for a key now.")
}

// pairedForAnother refuses a user the helper isn't paired for: it would end at
// every start, and be started again until the system gives up.
func (c commands) pairedForAnother(name string) error {
	if before, _, err := c.words(); err == nil && before != name {
		return fmt.Errorf("it is paired for the user %s; for %s, an admin of this computer runs cadenza-keyhelper reset and then cadenza-keyhelper allow %s", before, name, name)
	}
	return nil
}

func (c commands) showWords(out io.Writer) error {
	user, words, err := c.words()
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("the helper isn't paired yet: run cadenza key pair first")
	}
	if err != nil {
		return err
	}
	computer, err := os.Hostname()
	if err != nil {
		return err
	}
	return say(out, "User:     "+user+"\nComputer: "+computer+"\nWords:    "+strings.Join(words[:], " "))
}

func say(out io.Writer, line string) error {
	_, err := fmt.Fprintln(out, line)
	return err
}
