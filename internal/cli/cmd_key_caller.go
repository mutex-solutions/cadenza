//go:build linux || darwin

package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keyfill"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/memory"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func (a *App) handleKey(ctx context.Context, args keyArgs) error {
	restore, e := memory.ProtectCaller()
	if e != nil {
		return a.keyError("no key: lost")
	}
	defer func() { _ = restore() }()
	if args.Op == "browser" {
		return a.keyBrowser(ctx)
	}
	k, e := a.keyAgent(ctx, args)
	if k == nil {
		return e
	}
	c, e := k.contact(ctx, args)
	if e != nil {
		return e
	}
	defer c.Close()
	return k.receive(ctx, c, args)
}

// keyState is cadenza's own folder on this computer.
func (a *App) keyState() (string, error) {
	dir, err := a.configDir()
	if err == nil && !filepath.IsAbs(dir) {
		dir = filepath.Join(a.Cwd, dir)
	}
	return dir, err
}

// keyBrowser makes the folder of a browser that is to be filled.
func (a *App) keyBrowser(ctx context.Context) error {
	state, err := a.keyState()
	if err != nil {
		return a.keyError("no folder: " + err.Error())
	}
	a.sweepBrowsers(ctx)
	dir, err := keyfill.NewProfile(state)
	if err != nil {
		return a.keyError("no folder: cadenza couldn't make one in its own.")
	}
	return a.print(dir)
}

func (k *keyAgent) grant(ctx context.Context, name string) (w.Grant, error) {
	var list w.Grants
	if err := k.c.call(ctx, "key-grants", nil, nil, nil, &list); err != nil {
		return w.Grant{}, err
	}
	var last w.Grant
	for _, g := range list.Grants {
		if g.Name == name && validKeyID(g.ID) {
			if g.State != w.Closed {
				return g, nil
			}
			last = g
		}
	}
	return last, nil
}

func (k *keyAgent) contact(ctx context.Context, args keyArgs) (*net.UnixConn, error) {
	a := k.a
	info, _ := os.Lstat(k.path)
	c, e := keyDial(k.path)
	if e == nil {
		if args.Op == "run" && keyPeer(c) {
			_ = c.SetDeadline(time.Now().Add(15 * time.Second))
			if keyWrite(c, args.Plan) {
				return c, nil
			}
		}
		_ = c.Close()
	} else if !errors.Is(e, syscall.ENOENT) && !errors.Is(e, syscall.ECONNREFUSED) {
		return nil, a.keyError("no key: offline")
	}
	return k.reconcile(ctx, args, info, e == nil)
}

func (k *keyAgent) reconcile(ctx context.Context, args keyArgs, info os.FileInfo, connected bool) (*net.UnixConn, error) {
	a := k.a
	lock := lockKey(k.path)
	if lock != nil {
		defer lock.Close()
	}
	g, err := k.grant(ctx, args.Plan.Name)
	if err != nil {
		return nil, a.keyReadError(err)
	}
	if lock == nil || connected {
		if g.State == w.Closed {
			return nil, k.refuse(g.Result)
		}
		return nil, a.keyError("busy " + g.ID)
	}
	launch.EndMarked(k.mark()) // nobody watches over what is left of an earlier helper's runs
	if info != nil {
		removeSocket(k.path, info)
	}
	if g.ID != "" && g.State != w.Closed {
		k.end(ctx, g.ID, w.EndLost)
		return nil, k.refuse(w.Lost)
	}
	if args.Op == "run" {
		if g.Result == "" || g.Result == w.Ended && g.Until == 0 { // nothing was ever given that could have been stopped
			return nil, k.refuse(w.Refused)
		}
		return nil, k.refuse(g.Result)
	}
	c := k.spawn(lock, args)
	if c == nil {
		return nil, k.refuse(w.Lost)
	}
	return c, nil
}

const unclearScript = "no key: unclear. cadenza can't tell what would run %s: its first line has to name a program that is there. Your human was not asked. Give the interpreter and the script as the command instead."

func (k *keyAgent) refuse(reason string) error {
	switch reason {
	case w.Lost:
		return k.a.keyError("no key: lost. If this follows every ask, this sandbox ends the keeper: use key use.")
	case w.Refused, w.Stopped, w.Expired, w.Offline, w.FieldMissing, w.FieldAmbiguous, w.PageChanged, w.FieldBlocked, w.FillFailed, w.WrongSite:
	case keyChanged:
		return k.a.keyError("no key: changed. The program, what runs it, a file it is given or a settings file of its folder is another one now than when your human was asked. Ask again.")
	case keyUnfit:
		return k.a.keyError(checkCommand)
	case keyNoTree:
		return k.a.keyError("no key: sandbox. The helper can't tell which agent will run later commands: use cadenza key use here.")
	case keySandbox:
		return k.a.keyError("no key: sandbox. The helper can't confirm the same rules here. Run from the process tree that asked, or ask for the key inside the sandbox under another NAME.")
	case keyUnlocked:
		return k.a.keyError("no key: unlocked. This computer doesn't lock memory for keys (ulimit -l), and its swap isn't known to be encrypted. Your human was not asked. If they accept that a key may reach the disk, add --unlocked.")
	case kernel.ReasonNotPaired:
		return k.a.keyError("no key: not_paired. Your human has to allow this computer first: cadenza key pair.")
	case kernel.ReasonBlocked:
		return k.a.keyError("no key: blocked. Your human stopped requests from this computer. Carry on without it.")
	case kernel.ReasonStale:
		return k.a.keyError("no key: stale. This computer's clock is wrong.")
	case kernel.ReasonNeedsUpdate:
		return k.a.keyError("no key: needs_update. The server is older than this command.")
	case w.Over:
		reason = w.Expired
	default:
		reason = w.Stopped
	}
	return k.a.keyError("no key: " + reason)
}

func (k *keyAgent) receive(ctx context.Context, c *net.UnixConn, args keyArgs) error {
	a := k.a
	var reply keyReply
	if args.Op != "run" {
		wait, stop := signal.NotifyContext(ctx, keyCancelSignals()...)
		cancel := context.AfterFunc(wait, func() { _ = c.Close() })
		_ = c.SetDeadline(time.Now().Add(11 * time.Minute))
		ok := keyRead(c, &reply)
		if ok && len(reply.Notes) > 0 {
			for _, note := range reply.Notes {
				a.tell("%s\n", note)
			}
			reply = keyReply{}
			ok = keyRead(c, &reply)
		}
		if ok && reply.Error == "" && validKeyID(reply.ID) {
			a.tell("%s/settings/agent-keys/%s\n", k.server, reply.ID)
			reply = keyReply{}
			ok = keyRead(c, &reply)
		}
		cancel()
		stop()
		if !ok {
			return k.refuse(w.Lost)
		}
	} else if !keyRead(c, &reply) {
		return k.refuse(w.Offline)
	}
	return k.deliver(ctx, c, args, reply)
}

func (k *keyAgent) deliver(ctx context.Context, c *net.UnixConn, args keyArgs, reply keyReply) error {
	a := k.a
	if reply.Error != "" {
		if reply.Fits > 0 {
			a.tell("Fields on the page that would fit: %d\n", reply.Fits)
		}
		if reply.Error == w.Busy && validKeyID(reply.ID) {
			return a.keyError("busy " + reply.ID)
		}
		if reply.Error == keyUnclear {
			return a.keyError(fmt.Sprintf(unclearScript, reply.Script))
		}
		if reply.Error == kernel.ReasonTooMany {
			return a.keyWait(reply.Wait)
		}
		return k.refuse(reply.Error)
	}
	if reply.SignedIn {
		a.tell("Your human says they signed in. Look at the page again.\n")
		return nil
	}
	if reply.Until > 0 {
		a.tell("%s until %s\n", args.Plan.Name, time.Unix(reply.Until, 0).Format(time.RFC3339))
	} else {
		a.tell("once\n")
	}
	if reply.Filled {
		if reply.Submitted {
			a.tell("filled and submitted\n")
		} else {
			a.tell("filled, not submitted\n")
		}
		return nil
	}
	return k.follow(ctx, c, args, reply)
}

type keyBuffers struct {
	locked []keylocal.Secret
	raw    [][]byte
}

func (b *keyBuffers) allocate(n int) {
	for range n {
		var v []byte
		if m, e := memory.New(w.MaxValue); e == nil {
			b.locked = append(b.locked, m)
			v = m.Bytes()
		} else {
			v = make([]byte, w.MaxValue)
		}
		b.raw = append(b.raw, v)
	}
}

func (b *keyBuffers) wipe() {
	for _, v := range b.raw {
		clear(v)
	}
	for _, s := range b.locked {
		s.Wipe()
	}
	b.raw = nil
	b.locked = nil
}

// A background job may start with HUP or INT ignored. Do not turn either
// into a cancellation, or change the disposition inherited by the child.
func keyCancelSignals() []os.Signal {
	signals := []os.Signal{syscall.SIGTERM}
	for _, s := range []os.Signal{syscall.SIGINT, syscall.SIGHUP} {
		if !signal.Ignored(s) {
			signals = append(signals, s)
		}
	}
	return signals
}

func (a *App) keyWait(wait time.Duration) error {
	return a.keyError(fmt.Sprintf("no key: too_many. Too many requests. Ask again in %s.", max(wait, time.Second).Round(time.Second)))
}

func (a *App) keyReadError(err error) error {
	var limit *kernel.Error
	if errors.As(err, &limit) && limit.Kind == kernel.KindRateLimited {
		return a.keyWait(limit.RetryAfter)
	}
	return a.keyError("no key: offline")
}
