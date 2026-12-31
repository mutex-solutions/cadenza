//go:build linux || darwin

package cli

import (
	"cmp"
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
	defer k.others.Wait()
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

// grant is the session's last key of this name, and which others of it are open.
func (k *keyAgent) grant(ctx context.Context, name string) (own w.Grant, others []w.Grant, err error) {
	var list w.Grants
	if err := k.c.call(ctx, "key-grants", nil, nil, nil, &list); err != nil {
		return own, nil, err
	}
	for _, g := range list.Grants {
		switch open := g.State != w.Closed; {
		case !validKeyID(g.ID):
		case g.Name != name && open:
			others = append(others, g)
		case g.Name == name && (own.ID == "" || own.State == w.Closed):
			own = g
		}
	}
	return own, others, nil
}

func (k *keyAgent) contact(ctx context.Context, args keyArgs) (*net.UnixConn, error) {
	a := k.a
	info, _ := os.Lstat(k.path)
	if info == nil { // no helper: a sandbox may forbid to try, whatever is there
		return k.reconcile(ctx, args, nil, false)
	}
	c, e := keyDial(k.path)
	if e == nil {
		if args.Op == "run" && keyPeer(c) {
			_ = c.SetDeadline(time.Now().Add(15 * time.Second))
			if keyWrite(c, args.Plan) {
				return c, nil
			}
		}
		_ = c.Close()
	} else if errors.Is(e, os.ErrPermission) { // a sandbox; the lock says whether a helper has the name
		if args.Op == "run" {
			return nil, k.refuse(keySandbox)
		}
	} else if !errors.Is(e, syscall.ENOENT) && !errors.Is(e, syscall.ECONNREFUSED) {
		return nil, a.keyError("no key: offline")
	}
	return k.reconcile(ctx, args, info, e == nil)
}

func (k *keyAgent) reconcile(ctx context.Context, args keyArgs, info os.FileInfo, connected bool) (*net.UnixConn, error) {
	a := k.a
	lock, unwritable := lockKey(k.path)
	if lock != nil {
		defer lock.Close()
	}
	if unwritable != nil && args.Op != "run" {
		return nil, a.keyFolder(k.dir)
	}
	g, others, err := k.grant(ctx, args.Plan.Name)
	if err != nil {
		return nil, a.keyReadError(err)
	}
	if unwritable == nil {
		k.endOthers(ctx, others)
	}
	if lock == nil || connected {
		return nil, k.taken(args.Op, g, unwritable != nil)
	}
	launch.EndMarked(k.mark()) // nobody watches over what is left of an earlier helper's runs
	if info != nil {
		removeSocket(k.path, info)
	}
	if g.ID != "" && g.State != w.Closed {
		k.end(ctx, g.ID, w.EndLost)
		k.sayAll(ctx, brieflyLate)
		return nil, k.lastEnd(args.Op, w.Lost)
	}
	if args.Op == "run" {
		return nil, k.nothingToRun(g)
	}
	c := k.spawn(lock, args)
	if c == nil {
		return nil, k.refuse(w.Lost)
	}
	return c, nil
}

// nothingToRun is why a run finds no key where no helper holds the name.
func (k *keyAgent) nothingToRun(g w.Grant) error {
	if g.Result == "" || g.Result == w.Ended && g.Until == 0 { // nothing was ever given that could have been stopped
		return k.refuse(w.Refused)
	}
	return k.lastEnd("run", g.Result)
}

// taken is why this command can't have the name: its key ended, or a helper
// has it, or nobody can have it in this folder.
func (k *keyAgent) taken(op string, g w.Grant, unwritable bool) error {
	if g.State == w.Closed {
		return k.lastEnd(op, g.Result)
	}
	if unwritable {
		return k.a.keyFolder(k.dir)
	}
	return k.a.keyError("busy " + g.ID)
}

// lastEnd says how the key ended that the name had.
func (k *keyAgent) lastEnd(op, result string) error {
	if op == "run" && result == w.Lost {
		return k.refuse(keyGone)
	}
	return k.refuse(result)
}

const unclearScript = "no key: unclear. cadenza can't tell what would run %s: its first line has to name one interpreter that is there and that cadenza knows, such as sh, python3 or node, with no options but a few such as sh -eu, python3 -u or perl -w. Your human was not asked. Name the interpreter yourself: %s SCRIPT."

const shutScript = "no key: unclear. %s can't be read, so cadenza can't tell what it runs. Your human was not asked. Make it readable first."

const noFolder = "no key: no_folder. The folder %s isn't there, or can't be opened. Your human was not asked. Go to a folder that is there first."

const endedUnheard = "Ended: for two minutes cadenza couldn't hear from the server whether your human stopped this key. Check the connection and this computer's clock, then ask again."

const unsureStart = "no key: unclear. With %s cadenza can't tell which program starts, or in which folder. Your human was not asked. Go to the folder first and name the program by its whole path. This works: env NAME=VALUE PROGRAM [ARG...]."

const unknownOption = "no key: unclear. With %s after %s cadenza can't tell which file runs: that has to be a script that is there, with no options before it but a few such as sh -eu or python3 -u. Your human was not asked. Leave it out, or put the command into a script of its own and start that."

const unread = "no key: unread. The server answered, but couldn't read what this command said. Your human was not asked. One of the two may be older: run cadenza upgrade here, or have your human update the server."

const throughAnother = "no key: unclear. Start the program itself: a key can't be used through %s. Your human was not asked."

// notAsked is what the agent hears where the helper saw by itself that it
// couldn't give or keep the key.
var notAsked = map[string]string{
	keyTooLarge: fmt.Sprintf("no key: too_large. cadenza reads the program and the files this command is given before it asks, %d MB at most, and %d MB of settings and git hooks. Here it is more. Your human was not asked. Give it fewer or smaller files, or the folder they are in.", launch.MostGiven>>20, launch.MostSettings>>20),
	keyNoTree:   "no key: sandbox. The helper can't tell which agent will run later commands. Your human was not asked: use cadenza key use here, or keep the shell that started this open until it ends.",
	keyNoSocket: "no key: sandbox. The helper can't take later commands here. Your human was not asked: use cadenza key use here.",
	keyNoClock:  "no key: clock. The helper can't read here how long this computer has been on, so it couldn't end a key in time. Your human was not asked. Run this outside the sandbox.",
	keyUnlocked: "no key: unlocked. This computer doesn't lock memory for keys (ulimit -l), and its swap isn't known to be encrypted. Your human was not asked. If they accept that a key may reach the disk, add --unlocked.",
}

func (k *keyAgent) refuse(reason string) error {
	if words := notAsked[reason]; words != "" {
		return k.a.keyError(words)
	}
	switch reason {
	case w.Lost:
		return k.a.keyError("no key: lost. If this follows every ask, this sandbox ends the keeper: use key use.")
	case w.Refused, w.Stopped, w.Expired, w.Offline, w.FieldMissing, w.FieldAmbiguous, w.PageChanged, w.FieldBlocked, w.FillFailed, w.WrongSite:
	case keyChanged:
		return k.a.keyError("no key: changed. The program, what runs it, its folder, a file it is given or a settings file is another one now than when your human was asked. Ask again.")
	case keyGone:
		return k.a.keyError("no key: lost. The program that asked, or the helper that kept the key, has ended, or cadenza couldn't check the key for two minutes. Ask again, with ask as a command of its own.")
	case keyUnfit:
		return k.a.keyError(checkCommand)
	case keyUnread:
		return k.a.keyError(unread)
	case keySandbox:
		return k.a.keyError("no key: sandbox. The helper can't confirm the same rules here. Run from the process tree that asked, once the first command has ended, or ask for the key inside the sandbox under another NAME.")
	case kernel.ReasonNotPaired:
		return k.a.keyError("no key: not_paired. Your human has to allow this computer first: cadenza key pair.")
	case kernel.ReasonBlocked:
		return k.a.keyError("no key: blocked. Your human stopped requests from this computer. Carry on without it.")
	case kernel.ReasonStale:
		return k.a.keyError("no key: stale. The request is too old, or the clocks disagree. Check this computer's time, then ask again.")
	case kernel.ReasonStartLimit:
		return k.a.keyError("no key: limit. This key has started as many commands as one key may. Ask again for what you want to run.")
	case kernel.ReasonNeedsUpdate:
		return k.a.keyError("no key: needs_update. The server is older than this command.")
	case w.Over:
		reason = w.Expired
	default:
		return k.a.keyError("no key: used, or ended. Ask again.")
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

// whyNotAsked is what the agent hears where it isn't clear what the command would
// start, or where, or which part of the request doesn't fit, "" for any other
// reason.
func whyNotAsked(reply keyReply) string {
	switch reply.Error {
	case keyUnclear:
		return fmt.Sprintf(unclearScript, reply.Script, cmp.Or(reply.By, "INTERPRETER"))
	case keyShut:
		return fmt.Sprintf(shutScript, reply.Script)
	case keyNoFolder:
		return fmt.Sprintf(noFolder, reply.Script)
	case keyUnsure:
		if reply.By != "" {
			return fmt.Sprintf(unknownOption, reply.Script, reply.By)
		}
		return fmt.Sprintf(unsureStart, reply.Script)
	case keyThrough:
		return fmt.Sprintf(throughAnother, reply.Script)
	case keyUnfit:
		return reply.Script
	}
	return ""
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
		if said := whyNotAsked(reply); said != "" {
			return a.keyError(said)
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
		switch {
		case reply.Submitted:
			a.tell("filled and submitted\n")
		case reply.Pressed:
			a.tell("filled, not known if submitted. The button was pressed, but no form was seen to go to the site. Look at the page.\n")
		default:
			a.tell("filled. No button was pressed.\n")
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
	return a.keyError(fmt.Sprintf("no key: too_many. Too many requests. Try again in %s.", max(wait, time.Second).Round(time.Second)))
}

func (a *App) keyFolder(dir string) error {
	return a.keyError(fmt.Sprintf("no key: folder. cadenza can't use its own folder %s here, or can only read it. Your human was not asked. If this is a sandbox, run cadenza outside it.", dir))
}

func (a *App) keyReadError(err error) error {
	var limit *kernel.Error
	if errors.As(err, &limit) && limit.Kind == kernel.KindRateLimited {
		return a.keyWait(limit.RetryAfter)
	}
	if kernel.Is(err, kernel.KindInvalid) {
		return a.keyError(unread)
	}
	return a.keyError("no key: offline")
}
