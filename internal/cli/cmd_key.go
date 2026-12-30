package cli

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const (
	keySaysSize  = 200             // bytes of each text the person sees from the agent
	keyStopTime  = 5 * time.Second // for the program to end after a signal
	keySignalled = 128             // plus the signal's number: how a shell says that one ended a program
)

// keyPostPauses are the rests before a message whose answer was lost is sent
// again.
var keyPostPauses = []time.Duration{time.Second, 3 * time.Second}

const keyHelp = `cadenza key: let a program use a key that your human sends from their browser.

Usage:
  cadenza key use <profile> [--task TEXT] [--why TEXT] -- <program> [args]
  cadenza key pair      pair this computer's key helper with Cadenza, once
  cadenza key status    say whether the helper runs and is paired

Profiles: npm (read packages from registry.npmjs.org)
Example:  cadenza key use npm --why "read private packages" -- npm ci

use waits for your human, up to ten minutes: run it in the background. It says on stderr where they answer: tell them.
The program gets a pass that works only through
the helper, only for reading, and only until it ends. npm runs no install scripts meanwhile.
--task and --why (200 bytes each) are shown to your human as your words.
use exits with the program's own exit code. Without a key it doesn't start the program: it exits 3 after "no key: ...",
and 1, 3 or 5 after "error: ...". A signal that ends it gives 128 plus the signal's number.
After "no key: refused", don't ask again unless your human says so.
`

// cmdKey is cadenza key: args are what follows the word key.
func (a *App) cmdKey(ctx context.Context, args []string) error {
	var program []string
	end := slices.Index(args, "--")
	if end >= 0 {
		args, program = args[:end], args[end+1:]
	}
	f, err := parseFlags("key", args, []string{"task", "why"}, nil)
	if err != nil {
		return err
	}
	if len(f.pos) == 0 || f.pos[0] == "help" || slices.ContainsFunc(f.pos, isHelpToken) {
		_, err := fmt.Fprint(a.Stdout, keyHelp)
		return err
	}
	what, rest := f.pos[0], f.pos[1:]
	run, ok := map[string]func(context.Context, *flags) error{"pair": a.keyPair, "status": a.keyStatus}[what]
	if !ok && what != "use" {
		return kernel.Invalid("cadenza key has no %q", what).WithFix("run `cadenza key --help`")
	}
	if keySocketPath == "" { // as on Windows
		return kernel.Unavailable("cadenza key doesn't work on this system: there is no key helper for it").WithFix("carry on without the key")
	}
	if what == "use" {
		return a.keyUse(ctx, f, rest, program)
	}
	if len(rest) > 0 || end >= 0 {
		return kernel.Invalid("cadenza key %s takes no arguments", what).WithFix("run `cadenza key %s` alone", what)
	}
	return run(ctx, f)
}

// keyUse runs program with a pass for the key the person sends.
func (a *App) keyUse(ctx context.Context, f *flags, names, program []string) error {
	profile, cmd, err := a.keyProgram(names, program)
	if err == nil {
		_, err = a.keyFolder()
	}
	if err != nil {
		return err // before anybody is asked
	}
	signals := make(chan os.Signal, 8)
	for _, s := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		if !signal.Ignored(s) { // as under nohup
			signal.Notify(signals, s)
		}
	}
	defer signal.Stop(signals) // not before the last line is written
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // closes the connection that asked, which ends the request
	asked := cutBy(signals, cancel)
	g, err := a.askForKey(ctx, f, profile)
	if s := asked(); s != nil {
		a.keyLine("no key: stopped")
		return &exitError{signalled(s)}
	}
	var none noKey
	if errors.As(err, &none) {
		a.keyLine("no key: " + none.why)
		return &exitError{spec.ExitNotAllowed}
	}
	if err != nil {
		return err
	}
	code, err := a.runWithKey(ctx, g, profile, cmd, signals)
	a.keyLine(g.used())
	if err != nil {
		select {
		case s := <-signals: // it came before the program ran, and may be why that failed
			code = signalled(s)
		default:
			return err
		}
	}
	if code != 0 {
		return &exitError{code}
	}
	return nil
}

// keyProgram finds the profile and the program the arguments name.
func (a *App) keyProgram(names, program []string) (keywire.Profile, *exec.Cmd, error) {
	const example = "for example `cadenza key use npm -- npm ci`"
	if len(names) != 1 || len(program) == 0 {
		return keywire.Profile{}, nil, kernel.Invalid("cadenza key use takes one profile, then -- and the program").WithFix(example)
	}
	profiles := keywire.Profiles()
	i := slices.IndexFunc(profiles, func(p keywire.Profile) bool { return p.Name == names[0] })
	if i < 0 {
		return keywire.Profile{}, nil, kernel.Invalid("there is no profile %q", names[0]).WithFix(example)
	}
	path, err := exec.LookPath(program[0])
	if err != nil {
		return keywire.Profile{}, nil, kernel.Invalid("can't find the program %q", program[0]).WithFix("name one that is installed, " + example)
	}
	cmd := exec.Command(path, program[1:]...) //nolint:noctx // a signal ends it in its own way, not the end of a context
	cmd.Args[0], cmd.Dir, cmd.WaitDelay = program[0], a.Cwd, keyStopTime
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.Stdin, a.Stdout, a.Stderr
	return profiles[i], cmd, nil
}

// cutBy calls cancel at the first signal. asked ends that, and gives the
// signal if one came; a later one stays in signals.
func cutBy(signals <-chan os.Signal, cancel func()) (asked func() os.Signal) {
	done, came := make(chan struct{}), make(chan os.Signal, 1)
	go func() {
		defer close(came)
		select {
		case s := <-signals:
			cancel()
			came <- s
		case <-done:
		}
	}()
	return func() os.Signal {
		close(done)
		return <-came
	}
}

func signalled(s os.Signal) int {
	if n, ok := s.(syscall.Signal); ok {
		return keySignalled + int(n)
	}
	return spec.ExitError
}

// noKey is a request that ended without a key.
type noKey struct{ why string }

func (n noKey) Error() string { return "no key: " + n.why }

// noKeyWords say why there is no key, by the helper's word. Any other word
// means that asking again may help.
var noKeyWords = map[string]string{
	"refused":           "refused",
	"expired":           "expired",
	keywire.EndDeadline: "expired",
	keywire.EndStop:     "stopped",
	"cancelled":         "stopped",
	keywire.EndAdmin:    "the warning about this computer changed, ask again",
}

const keyLost = "lost, ask again"

func noKeyFor(why string) noKey {
	if words := noKeyWords[why]; words != "" {
		return noKey{words}
	}
	return noKey{keyLost}
}

// keyGrant is a request that got its key. It lives as long as sock is open.
type keyGrant struct {
	sock         *keySock
	id           string
	pass, issuer string
}

// askForKey asks the person and waits. The error is a noKey when it was asked
// and there is none.
func (a *App) askForKey(ctx context.Context, f *flags, profile keywire.Profile) (*keyGrant, error) {
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return nil, err
	}
	ask := keywire.Control{Op: "ask", Profile: profile.Name, SaysAgent: c.sess.Agent, SaysTask: f.str("task"), SaysWhy: f.str("why")}
	for name, text := range map[string]string{"--agent-name": ask.SaysAgent, "--task": ask.SaysTask, "--why": ask.SaysWhy} {
		if len(text) > keySaysSize || !utf8.ValidString(text) || !kernel.OneCleanLine(text) {
			return nil, kernel.Invalid("%s is not one line of plain text of at most %d bytes", name, keySaysSize).WithFix("shorten it")
		}
	}
	// A request the server never gets keeps the helper busy for minutes, so
	// first see that it answers this session.
	var home keywire.Context
	if err := c.call(ctx, "key-context", nil, nil, nil, &home); err != nil {
		return nil, err
	}
	k, hello, err := a.keyHello(ctx)
	if err != nil {
		return nil, err
	}
	r, err := k.Do(ask)
	if err != nil {
		return nil, err
	}
	if !r.OK {
		return nil, refusedAsk(r.Why)
	}
	posted, err := c.postKey(ctx, "key-ask", keywire.Post{Request: r.Request, Sig: r.Sig})
	if err != nil {
		return nil, err
	}
	a.warnKey(hello.Admin, signedAdmin(r.Request), posted.Warned)
	where := home.Server // what a browser on any computer opens
	if !keywire.CanonicalHTTPS(where) {
		where = c.server
	}
	a.keyLine("waiting for your human, up to ten minutes: " + where + "/settings/agent-keys/" + url.PathEscape(r.ID))
	got, err := k.Do(keywire.Control{Op: "wait", ID: r.ID})
	if err != nil {
		return nil, noKey{keyLost}
	}
	if !got.OK {
		return nil, noKeyFor(got.Why)
	}
	return &keyGrant{sock: k, id: r.ID, pass: got.Pass, issuer: got.Issuer}, nil
}

// keyHello opens a connection to the key helper and greets it. The end of ctx
// closes it.
func (a *App) keyHello(ctx context.Context) (*keySock, keywire.Reply, error) {
	k, err := a.keySocket(ctx)
	var hello keywire.Reply
	if err == nil {
		hello, err = k.Do(keywire.Control{Op: "hello"})
	}
	if err == nil && !hello.OK {
		err = kernel.Unavailable("the key helper gave no answer")
	}
	var e *kernel.Error
	if errors.As(err, &e) {
		// It also closes the connection of a user it wasn't told of.
		err = e.WithFix("carry on without the key, or ask your human to install the key helper and to run `cadenza-keyhelper allow <user>`, both in a login no agent runs in")
	}
	return k, hello, err
}

func refusedAsk(why string) error {
	switch why {
	case "not_paired":
		return kernel.Conflict("this computer's key helper is not paired").WithFix("run `cadenza key pair`")
	case "busy":
		return kernel.Conflict("the key helper is busy with another request").WithFix("wait until that one is over, at most eleven minutes, then ask again")
	case keywire.EndAdmin:
		return kernel.Conflict("the key helper can't store what it found out about this computer").WithFix("ask your human whether the disk is full, then ask again")
	case keywire.EndClock:
		return kernel.Conflict("the key helper can't read this computer's clock").WithFix("ask your human to restart the key helper, then ask again")
	}
	return kernel.Conflict("the key helper refused to ask").WithFix("check the text of --task, --why and --agent-name, and ask your human to update the key helper")
}

// postKey sends what the helper signed, and sends it again when the answer was
// lost: the server takes the same message once.
func (c *client) postKey(ctx context.Context, name string, in keywire.Post) (out spec.KeyStateWarned, err error) {
	for _, pause := range keyPostPauses {
		if err = c.call(ctx, name, nil, nil, in, &out); !kernel.Is(err, kernel.KindUnavailable) {
			return out, err
		}
		if err := c.a.Sleep(ctx, pause); err != nil {
			return out, err
		}
	}
	return out, c.call(ctx, name, nil, nil, in, &out)
}

// signedAdmin is the warning in a signed request. One that can't be read here
// says nothing about the computer.
func signedAdmin(request string) keywire.Admin {
	r, err := keywire.ParseRequest([]byte(request))
	if err != nil {
		return keywire.AdminUnknown
	}
	return r.Admin
}

// warnKey says the strongest of the warnings, if there is one.
func (a *App) warnKey(found ...keywire.Admin) {
	switch keywire.Strongest(found...) {
	case keywire.AdminYes:
		a.keyLine("warning: agents on this computer run as an administrator and can take the key")
	case keywire.AdminUnknown:
		a.keyLine("warning: Cadenza could not check this computer; an agent may be able to take the key")
	}
}

// keyLine writes one line on stderr, beside what the program writes there.
func (a *App) keyLine(line string) {
	if a.JSON {
		a.notice(line)
		return
	}
	a.tell("%s\n", line)
}

// runWithKey runs the program with its pass, and gives its exit code. When it
// returns, the way to the helper is closed and the certificates are gone.
func (a *App) runWithKey(ctx context.Context, g *keyGrant, profile keywire.Profile, cmd *exec.Cmd, signals <-chan os.Signal) (code int, err error) {
	if g.pass == "" {
		return 0, kernel.Unavailable("the key helper gave no pass").WithFix("ask again")
	}
	certificates, remove, err := a.keyCertFile([]byte(g.issuer))
	if err != nil {
		return 0, err
	}
	defer remove()
	node, err := keyNodeFile(filepath.Dir(certificates), profile)
	if err != nil {
		return 0, err
	}
	adapter, stop, err := a.keyAdapter(ctx, g.id)
	if err != nil {
		return 0, err
	}
	defer stop()
	cmd.Env = keyEnv(os.Environ(), profile, adapter, certificates, node, g.pass)
	if err := cmd.Start(); err != nil {
		return 0, kernel.Invalid("can't start %q", cmd.Args[0]).WithFix("check that it is a program this user may run, then ask again")
	}
	return waitFor(cmd, signals), nil
}

// waitFor gives the exit code of the running cmd. The first signal is handed
// on, and the program then has a moment to end. Later ones change nothing: the
// certificate folder sends each a second time.
func waitFor(cmd *exec.Cmd, signals <-chan os.Signal) (code int) {
	over := make(chan struct{})
	go func() {
		defer close(over)
		_ = cmd.Wait() // ProcessState says how it ended
	}()
	var late <-chan time.Time
	for {
		select {
		case <-over:
			return endOf(cmd.ProcessState)
		case s := <-signals:
			if late == nil {
				_ = cmd.Process.Signal(s)
				late = time.After(keyStopTime)
			}
		case <-late:
			_ = cmd.Process.Kill()
		}
	}
}

func endOf(p *os.ProcessState) int {
	if s, ok := p.Sys().(syscall.WaitStatus); ok && s.Signaled() {
		return signalled(s.Signal())
	}
	return p.ExitCode()
}

// used ends the request, and says how often the key was used, and whether the
// person stopped it.
func (g *keyGrant) used() string {
	r, err := g.sock.Do(keywire.Control{Op: "end", ID: g.id})
	switch {
	case err != nil || !r.OK || r.Uses < 0:
		return "last use not reported"
	case r.Why == keywire.EndStop:
		return "stopped, " + timesUsed(r)
	}
	return timesUsed(r)
}

func timesUsed(r keywire.Reply) string {
	if r.Uses == 0 {
		return "key not used"
	}
	times := fmt.Sprintf("%d times", r.Uses)
	if r.Uses == 1 {
		times = "1 time"
	}
	if r.Last <= 0 {
		return "key used " + times + ", last reply missing"
	}
	return fmt.Sprintf("key used %s, last reply %d", times, r.Last)
}

// pairedNext is what comes after pairing, by what the server says of the
// computer.
var pairedNext = map[string]string{
	"pending": "ask your human to read the words with `cadenza-keyhelper words`, in a login of this computer no agent runs in, " +
		"and to compare them in Cadenza under Settings, Keys for agents",
	"approved": "ask for a key, for example `cadenza key use npm -- npm ci`",
	"blocked":  "carry on without the key; only your human can allow this computer again",
}

// keyPair names this computer's helper to the server. Doing it again is safe.
func (a *App) keyPair(ctx context.Context, f *flags) error {
	c, err := a.agentClient(ctx, f)
	if err != nil {
		return err
	}
	var home keywire.Context
	if err := c.call(ctx, "key-context", nil, nil, nil, &home); err != nil {
		return err
	}
	k, hello, err := a.keyHello(ctx)
	if err != nil {
		return err
	}
	defer k.Raw().Close()
	r, err := k.Do(keywire.Control{Op: "pair", Server: home.Server, Account: home.Account, Machine: home.Machine})
	if err != nil {
		return err
	}
	if !r.OK {
		return refusedPair(r.Why)
	}
	posted, err := c.postKey(ctx, "key-helper-pair", keywire.Post{Statement: r.Statement, Sig: r.Sig})
	if err != nil {
		return err
	}
	next, ok := pairedNext[posted.State]
	if !ok {
		return badAnswer(c.server)
	}
	a.warnKey(hello.Admin, posted.Warned)
	return a.print(map[string]string{"state": posted.State, "helper": hello.Helper, "next": next})
}

func refusedPair(why string) error {
	switch why {
	case "not_https":
		return kernel.Conflict("the key helper works only with a server that has an https address").WithFix("ask your human to set the server's public address to https")
	case "paired":
		return kernel.Conflict("the key helper is paired with another server, account or computer").
			WithFix("ask your human to run `cadenza-keyhelper reset` as an administrator, in a login no agent runs in; then run `cadenza key pair` again")
	}
	return kernel.Unavailable("the key helper could not store the pairing").WithFix("ask your human whether the disk is full, then run `cadenza key pair` again")
}

// keyStatus says what the helper on this computer says of itself.
func (a *App) keyStatus(ctx context.Context, _ *flags) error {
	k, hello, err := a.keyHello(ctx)
	if err != nil {
		return err
	}
	defer k.Raw().Close()
	out := map[string]string{"state": "paired", "helper": hello.Helper}
	if !hello.Paired {
		out["state"], out["next"] = "not paired", "run `cadenza key pair`"
	}
	a.warnKey(hello.Admin)
	return a.print(out)
}
