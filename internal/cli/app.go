package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// App is one invocation of the CLI. Everything it touches outside the
// process is a field, so tests can run it in isolation.
type App struct {
	// lastServer is the server address of the latest call.
	lastServer atomic.Value
	// mcpSession is the session of a running `cadenza mcp` whose client
	// names none.
	mcpSession atomic.Pointer[agentSession]
	// mcpKeys are the keys that session got: an ownKey for each server.
	mcpKeys sync.Map
	// places are where each server said last that its files are: a
	// *spec.LinkPlaces by the server's address.
	places    sync.Map
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	Getenv    func(string) string
	HTTP      *http.Client
	ConfigDir string // ~/.config/cadenza unless set
	Cwd       string
	Home      string
	Version   string
	Hostname  string
	// Sleep is used between polls (pairing); tests make it instant.
	Sleep  func(context.Context, time.Duration) error
	spread func(time.Duration) time.Duration
	// OpenURL opens a link in the desktop browser; nil where there is none.
	OpenURL func(string) error
	// Self is how `cadenza upgrade` finds releases and replaces this binary.
	Self Self
	// JSON prints results and errors as JSON for agents (--json or
	// CADENZA_OUTPUT=json); otherwise they are written for a person.
	JSON bool
	// args are the command's arguments: an error that starts with one keeps
	// it as it was typed.
	args []string
	keys keySwitch
	// fileLimit is the largest file a command saves, maxFileDownload unless
	// a test sets it.
	fileLimit int64
}

// NewApp returns an App wired to the real process environment.
func NewApp(version string) *App {
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	return &App{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv,
		HTTP: newHTTPClient(), Cwd: cwd, Home: home, Version: version, Hostname: host, Sleep: sleepCtx, spread: rand.N[time.Duration],
		OpenURL: desktopOpener(runtime.GOOS, os.Getenv), Self: defaultSelf()}
}

// restartPause adds up to a fifth, keeping the longest retries under the cap.
func (a *App) restartPause(pause time.Duration) time.Duration {
	if a.spread == nil || pause < 5 {
		return pause
	}
	base := min(pause, waitRetryMax*5/6)
	return base + 1 + a.spread(base/5)
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// command is one subcommand: its definition in the spec and how it runs.
type command struct {
	spec.Command
	run func(ctx context.Context, a *App, args []string) error
	// renamedTo marks an old name kept for one release: it still works,
	// prints a one-line notice and is left out of help.
	renamedTo string
}

// runners are the code behind each command in spec.Commands.
var runners = map[string]func(ctx context.Context, a *App, args []string) error{
	"login": cmdLogin, "logout": cmdLogout, "post": cmdShow, "ask": cmdAsk, "withdraw": cmdWithdraw, "wait": cmdWait, "inbox": cmdResponses,
	"reply": cmdReply, "files": cmdFiles, "done": cmdDone, "archive": cmdArchive, "people": cmdPeople, "trace": cmdTrace, "comment": cmdComment, "draw": cmdDraw, "note-save": cmdNoteSave, "artifacts": cmdThreads, "templates": cmdTemplates, "add-template": cmdMakeTemplate,
	"list": cmdList, "open": cmdOpen, "plan-check": cmdPlanCheck, "hosts": cmdHosts, "share": cmdShare,
	"setup": cmdSetup, "mcp": cmdMCP, "status": cmdStatus, "version": cmdVersion, "upgrade": cmdUpgrade,
}

// renamed are old command names, kept for one release.
var renamed = map[string]string{"show": "post", "responses": "inbox", "make-template": "add-template", "threads": "artifacts"}

func commands() map[string]command {
	out := map[string]command{}
	for _, c := range spec.Commands {
		run, ok := runners[c.Name]
		if !ok {
			panic("cli: no code for command " + c.Name)
		}
		out[c.Name] = command{Command: c, run: run}
	}
	for old, now := range renamed {
		c := out[now]
		c.renamedTo = now
		out[old] = c
	}
	return out
}

// deprecated tells the agent an old name still works but has a new one.
func (a *App) deprecated(old, now string) {
	a.tell("cadenza: %s is now %s; the old name stops working in a later release\n", old, now)
}

// Run runs the CLI and returns the process exit code.
func (a *App) Run(args []string) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.keys.on = false // an earlier run's yes was for that command only
	if len(args) == 0 {
		a.usage()
		return 0
	}
	if args[0] == "--version" || args[0] == "-v" {
		args = append([]string{"version"}, args[1:]...)
	}
	if args = globalsLast(args); len(args) == 0 {
		a.usage()
		return 0
	}
	if code, done := a.keyCommand(ctx, args); done {
		return code
	}
	// Help never dispatches a command, so no command or guide refresh runs.
	if code, done := a.helpCommand(args); done {
		return code
	}
	args, asked := takeJSONFlag(args)
	if len(args) == 0 {
		a.usage()
		return 0
	}
	a.JSON = a.JSON || asked || a.wantsJSON(args[0])
	cmd := commands()[args[0]]
	if cmd.renamedTo != "" {
		a.deprecated(args[0], cmd.renamedTo)
	}
	if cmd.Name != "setup" && a.Getenv(noGuideRefreshEnv) != "1" {
		a.refreshGuides()
	}
	a.args = args[1:]
	if cmd.Agent {
		a.warnUnnamed(cmd.Name, args[1:])
	}
	return a.exitCode(cmd.run(ctx, a, args[1:]))
}

// exitCode is the process exit code after a command; it prints an error that
// has not been printed yet.
func (a *App) exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ex *exitError
	if errors.As(err, &ex) {
		return ex.code
	}
	return a.fail(err)
}

// globalsLast moves global flags typed before the command behind it, where
// the commands read them: `cadenza --json status` is `cadenza status --json`.
func globalsLast(args []string) []string {
	n := 0
	for n < len(args) {
		name, _, hasValue := splitFlag(args[n])
		var global *spec.Flag
		for i, g := range spec.GlobalFlags {
			if g.Name == name && name != "help" && strings.HasPrefix(args[n], "--") {
				global = &spec.GlobalFlags[i]
			}
		}
		if global == nil {
			break
		}
		n++
		if global.Value && !hasValue && n < len(args) {
			n++
		}
	}
	if n == 0 || n == len(args) {
		return args[n:]
	}
	out := append([]string{args[n]}, args[:n]...)
	return append(out, args[n+1:]...)
}

// wantsJSON reports whether command prints JSON without --json.
func (a *App) wantsJSON(command string) bool {
	// The upgrade probe of 0.2.8 to 0.2.11 sets only noGuideRefreshEnv and
	// reads JSON, so a release must answer it in JSON for those to upgrade.
	oldProbe := command == "version" && a.Getenv(noGuideRefreshEnv) == "1"
	return a.Getenv("CADENZA_OUTPUT") == "json" || jsonOnly[command] || oldProbe
}

func (a *App) usage() {
	fmt.Fprintln(a.Stdout, "cadenza: post your work to your human and ask them questions.\n\n"+
		"Getting started:\n"+
		"  cadenza login cadenza.mutex.solutions  pair with Cadenza Hosted, or cadenza login <address> with your own server\n"+
		"  cadenza setup                          teach your agents to use Cadenza\n"+
		"  cadenza status                         check the pairing\n\nUsage:")
	names := make([]string, 0)
	for n, c := range commands() {
		if c.renamedTo == "" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	width := 0
	for _, n := range names {
		width = max(width, utf8.RuneCountInString(commands()[n].Usage))
	}
	for _, n := range names {
		c := commands()[n]
		fmt.Fprintf(a.Stdout, "  cadenza %-*s  %s\n", width, c.Usage, firstSentence(c.Summary()))
	}
	fmt.Fprintln(a.Stdout, "\nGlobal, before or after the command: --json (output for programs and agents), --session <id> with --agent-name <name> (agent session, if your agent sets none), --server <url>.\nHelp: cadenza help <command>, or cadenza <command> --help.\nGuide: cadenza setup, or https://github.com/mutex-solutions/cadenza/blob/main/docs/cadenza.md")
}

// firstSentence cuts s after its first sentence; "e.g." and "i.e." end none.
func firstSentence(s string) string {
	for from := 0; ; {
		i := strings.Index(s[from:], ". ")
		if i < 0 {
			return s
		}
		end := from + i + 1
		if !strings.HasSuffix(s[:end], "e.g.") && !strings.HasSuffix(s[:end], "i.e.") {
			return s[:end]
		}
		from = end
	}
}

// exitError ends the command with a specific exit code, having printed its output.
type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("exit %d", e.code) }

// fail prints an error as JSON on stderr and returns its exit code.
func (a *App) fail(err error) int {
	var ke *kernel.Error
	if !errors.As(err, &ke) {
		ke = &kernel.Error{Kind: kernel.KindInternal, Msg: err.Error()}
	}
	out := map[string]string{"error": ke.Msg, "kind": string(ke.Kind)}
	if ke.Fix != "" {
		out["fix"] = ke.Fix
	}
	if ke.Err != nil && ke.Kind != kernel.KindUnavailable {
		out["error"] = ke.Msg + ": " + ke.Err.Error()
	}
	if a.JSON {
		b, _ := json.Marshal(out)
		fmt.Fprintln(jsonText{a.Stderr}, string(kernel.PlainJSON(b)))
	} else {
		a.tell("error: %s\n", errorSentence(out["error"], a.args))
		if out["fix"] != "" {
			a.tell("  fix: %s\n", out["fix"])
		}
	}
	return spec.ExitOf(ke.Kind)
}

// print writes v on stdout: for a person, or with --json as one line of JSON.
// Commands such as `cd dir && cadenza setup` stay readable, and a web page
// can be copied: no \u0026 or \u003c, also where an older server wrote them.
func (a *App) print(v any) error {
	v = a.reachableURLs(v)
	if !a.JSON {
		return human(plainText{a.Stdout}, v)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(jsonText{a.Stdout}, string(kernel.PlainJSON(b)))
	return err
}

// reachableURLs points a link the server built on localhost (no
// CADENZA_PUBLIC_URL set) at the address this CLI reached it on.
func (a *App) reachableURLs(v any) any {
	fix := func(raw string) string {
		u, err := url.Parse(raw)
		last, _ := a.lastServer.Load().(string)
		base, berr := url.Parse(last)
		if err != nil || berr != nil || base.Host == "" || !isLoopback(u.Hostname()) || isLoopback(base.Hostname()) {
			return raw
		}
		u.Scheme, u.Host = base.Scheme, base.Host
		return u.String()
	}
	if _, isMap := v.(map[string]string); !isMap {
		// Structs print by their JSON, so look at that.
		if raw, err := json.Marshal(v); err == nil && bytes.Contains(raw, []byte(`"url"`)) {
			var m map[string]any
			if json.Unmarshal(raw, &m) == nil {
				v = m
			}
		}
	}
	switch m := v.(type) {
	case map[string]string:
		if s, ok := m["url"]; ok {
			m["url"] = fix(s)
		}
	case map[string]any:
		if s, ok := m["url"].(string); ok {
			m["url"] = fix(s)
		}
	}
	return v
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
