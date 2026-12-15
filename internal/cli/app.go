// Package cli is the `cadenza` command agents run on each machine (plan D2,
// D3): it pairs the machine, keeps one key per agent session, converts and
// uploads files straight to storage, and prints short JSON. Nothing runs in
// the background.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// App is one invocation of the CLI. Everything it touches outside the
// process is a field, so tests can run it in isolation.
type App struct {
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
	Sleep func(context.Context, time.Duration) error
	// OpenURL opens a link in the desktop browser; nil where there is none.
	OpenURL func(string) error
	// Self is how `cadenza upgrade` finds releases and replaces this binary.
	Self Self
}

// NewApp returns an App wired to the real process environment.
func NewApp(version string) *App {
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	return &App{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv,
		HTTP: &http.Client{Timeout: 0}, Cwd: cwd, Home: home, Version: version, Hostname: host, Sleep: sleepCtx,
		OpenURL: desktopOpener(runtime.GOOS, os.Getenv), Self: defaultSelf()}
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
	"login": cmdLogin, "logout": cmdLogout, "post": cmdShow, "ask": cmdAsk, "wait": cmdWait, "inbox": cmdResponses,
	"reply": cmdReply, "done": cmdDone, "threads": cmdThreads, "templates": cmdTemplates, "add-template": cmdMakeTemplate,
	"list": cmdList, "open": cmdOpen, "plan-check": cmdPlanCheck, "hosts": cmdHosts, "share": cmdShare,
	"setup": cmdSetup, "mcp": cmdMCP, "status": cmdStatus, "version": cmdVersion, "upgrade": cmdUpgrade,
}

// renamed are old command names, kept for one release.
var renamed = map[string]string{"show": "post", "responses": "inbox", "make-template": "add-template"}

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
	fmt.Fprintf(a.Stderr, "cadenza: %s is now %s; the old name stops working in a later release\n", old, now)
}

// Run runs the CLI and returns the process exit code.
func (a *App) Run(args []string) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		a.usage()
		return 0
	}
	cmd, ok := commands()[args[0]]
	if !ok {
		fmt.Fprintf(a.Stderr, "cadenza: unknown command %q\n\n", args[0])
		a.usage()
		return spec.ExitError
	}
	if cmd.renamedTo != "" {
		a.deprecated(args[0], cmd.renamedTo)
	}
	if cmd.Name != "setup" && a.Getenv(noGuideRefreshEnv) != "1" {
		a.refreshGuides()
	}
	err := cmd.run(ctx, a, args[1:])
	if err == nil {
		return 0
	}
	var ex *exitError
	if errors.As(err, &ex) {
		return ex.code
	}
	return a.fail(err)
}

func (a *App) usage() {
	fmt.Fprintln(a.Stdout, "cadenza: post your work to your human and ask them questions.\n\nUsage:")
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
	fmt.Fprintln(a.Stdout, "\nGlobal: --session <id> (agent session, if your agent sets none), --server <url>.\nGuide: cadenza setup, or https://github.com/mutex-solutions/cadenza/blob/main/docs/cadenza.md")
}

func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i > 0 {
		return s[:i+1]
	}
	return s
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
	b, _ := json.Marshal(out)
	fmt.Fprintln(a.Stderr, string(b))
	if ke.Kind == kernel.KindUnavailable {
		return spec.ExitUnreachable
	}
	return spec.ExitError
}

// print writes v as one line of JSON on stdout.
// Commands such as `cd dir && cadenza setup` stay readable: no \u0026.
func (a *App) print(v any) error {
	enc := json.NewEncoder(a.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
