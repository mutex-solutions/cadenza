package cli

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/media"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const keyHelp = `cadenza key pair | status
  Compare the eight words in your own terminal on each phone and browser.
cadenza key use NAME --why TEXT [--field KIND:VARIABLE[:LABEL]] [--stdin] [--env NAME=VALUE] -- PROGRAM [ARG...]
cadenza key ask NAME --for 15m|1h|1d --why TEXT [same options] -- PROGRAM [ARG...]
cadenza key run NAME -- PROGRAM [ARG...]
  use runs once. ask runs the first command and asks for time for any command.
  Commands run where the key was asked for. run from a sandbox that is stricter than that is refused:
  ask inside the sandbox instead. On a Mac this can't be told: there run leaves the caller's sandbox.
  The person may choose Once instead. Allow ten minutes to answer; background it if needed.
  On Linux the helper can't compare Landlock rules or the contents of seccomp filters within the agent's process tree.
  Use --stdin wherever the program can read a key there: each field is a line of its input. Example:
    cadenza key use TOKEN --stdin --why TEXT -- gh auth login --with-token
  Without --stdin the key goes into the variable NAME, for programs that take nothing else: every other program of
  the same user can read it there while the program runs. Quote "$NAME" inside single-quoted sh -c scripts.
  Programs may keep or reveal values.
  The program doesn't get your environment, only PATH with the system's folders and its own, HOME, USER, LANG, LC_*,
  TERM, TZ, TMPDIR, XDG_RUNTIME_DIR and CADENZA_RUN, by which cadenza finds what it started. Add another one with
  --env NAME=VALUE, e.g. a proxy or KUBECONFIG: your human sees it, and later runs get it too. Names that make a program load or run something are refused.
  On a Mac your server's certificate has to be trusted in the keychain: SSL_CERT_FILE is not read there.
  Where memory can't be locked and swap may be readable, nothing is asked without --unlocked.
  The program that gets a key is an ordinary one: its own memory may go to the swap.
  Literal matches are masked separately on each output, not changed or encoded copies.
cadenza key use NAME --site ORIGIN --fill PROFILE --field username --field password [--submit ID] --why TEXT
  Start a fresh local Chromium in a folder that cadenza makes. It writes what is typed to its profile:
    profile="$(cadenza key browser)"
    chromium --user-data-dir="$profile" --remote-debugging-port=0
  Then --fill "$profile": cadenza removes that folder once the browser has ended.
  Other programs running as you can copy files from that folder at any time.
  Another folder, or the port (the first line of DevToolsActivePort there), works too, but is never removed:
  your human sees that this browser keeps what is filled in. Never use a profile somebody keeps.
  Open just one tab at the exact HTTPS origin
  (HTTP only for localhost, 127.0.0.1 or [::1]). No frames or typing by focus.
  --field KIND[:ID|:name=NAME][:LABEL] finds username, password, otp, token or other.
  Ask for otp alone with use. Only same-site POST forms can be submitted. Filled is not signed in.
  A site that takes only a passkey: use NAME --site ORIGIN --fill PROFILE --field passkey --why TEXT.
  Nothing is filled: your human signs in at that browser and says so. Then look at the page again.
  ask --for also works for a site. Repeat the same plan in that tab with cadenza key run NAME.
  A sign-in that runs out by itself does not end a key it gave.
  After Stop, or when the time is over, nothing new starts. Running commands end too.
  So does what they started, also in the background; after use it ends with the command.
  On a Mac a process that cut every tie to its command can be missed.
  To run a script directly, use #!/absolute/interpreter or #!/usr/bin/env name on its first line.
  Use one name on the system path, without options. Otherwise use -- INTERPRETER SCRIPT.
  Before the first command starts, the helper checks the program, file arguments and their interpreters.
  It refuses an unreadable program or runnable file argument unless only the system can change it.
  If it detects a change since your human was asked, it stops. It compares contents where it can;
  large or unreadable programs are compared by size and time. What these load or start themselves isn't compared.
  Settings of the folder and the home count too: your human sees that on the card.
  Copied keys and signed-in sessions go on.
`

func (a *App) keyError(message string) error {
	a.tell("%s\n", message)
	return &exitError{code: 3}
}

func (a *App) cmdKey(ctx context.Context, args []string) error {
	if len(args) == 1 && isHelpToken(args[0]) {
		_, err := fmt.Fprint(a.Stdout, keyHelp)
		return err
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return a.keyError("Keys for agents need Linux or macOS.")
	}
	// The detached copy still passes both feature checks. Its inherited
	// private socket and lock, not a user setting, identify the caller.
	if len(args) == 3 && args[0] == "--server" && args[2] == "--keeper" {
		return a.keeperChild(ctx, serverFlag(args))
	}
	k, ok := parseKey(args, a.Cwd)
	if k.tooLong {
		return a.keyError(fmt.Sprintf("The command and its variables together can have at most %d bytes. Shorten them and try again.", w.MaxCommand))
	}
	if k.refused != "" {
		return a.keyError(fmt.Sprintf(refusedVariable, k.refused))
	}
	if !ok {
		return a.keyError(checkCommand)
	}
	return a.handleKey(ctx, k)
}

type keyArgs struct {
	tooLong  bool
	Op, Port string // Port is also the folder of the browser's profile
	Unlocked bool   // go on where memory can't be locked and the swap is readable
	Plan     w.Request
	flags    *flags
	refused  string // the name of a variable no program is given
}

const refusedVariable = "No program gets a variable named %s here: it decides what the program loads or runs, and the card can't show that. Leave it out."

const checkCommand = "Check the command and --why. Run cadenza key --help."

func commandBytes(argv, env []string) int {
	n := 0
	for _, parts := range [][]string{argv, env} {
		for _, arg := range parts {
			n += len(arg) + 1
		}
	}
	return n
}

func parseKey(args []string, cwd string) (keyArgs, bool) {
	var k keyArgs
	var argv []string
	if i := slices.Index(args, "--"); i >= 0 {
		argv = args[i+1:]
		args = args[:i]
		if len(argv) == 0 {
			return k, false
		}
	}
	f, e := parseFlags("key", args, []string{"why", "for", "site", "fill", "field", "submit", "env"}, []string{"stdin", "unlocked"})
	if e != nil || len(f.pos) == 0 || !validKeyText(args, argv, cwd) {
		return k, false
	}
	if commandBytes(argv, f.all("env")) > w.MaxCommand {
		k.tooLong = true
		return k, false
	}
	k.flags = f
	k.Op = f.pos[0]
	k.Port = f.str("fill")
	k.Unlocked = f.bool("unlocked")
	return k.withCommand(argv, cwd)
}

func (k keyArgs) withCommand(argv []string, cwd string) (keyArgs, bool) {
	f := k.flags
	if !k.validFlags() {
		return k, false
	}
	if slices.Contains([]string{"pair", "status", "browser"}, k.Op) {
		return k, len(f.pos) == 1 && len(argv) == 0 && len(f.bools) == 0
	}
	if len(f.pos) != 2 || !k.destination(argv, cwd) || !validKeyName(k.Plan.Name) {
		return k, false
	}
	if k.Op == "run" {
		return k, true
	}
	return k.withFields()
}

func (k keyArgs) validFlags() bool {
	f := k.flags
	for name, vs := range f.values {
		if name != "field" && name != "env" && len(vs) != 1 || vs[0] == "" {
			return false
		}
		if name != "server" && k.Op != "use" && k.Op != "ask" && (k.Op != "run" || name != "session" && name != "agent-name") {
			return false
		}
	}
	return true
}

func (k *keyArgs) destination(argv []string, cwd string) bool {
	f := k.flags
	r := &k.Plan
	r.Name = f.pos[1]
	r.Why = f.str("why")
	r.Site = f.str("site")
	r.Submit = f.str("submit")
	if len(argv) > 0 {
		r.Argv = argv
		r.Folder = cwd
		path, e := exec.LookPath(argv[0])
		if e != nil {
			return false
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		r.Program = path
		// Found before anybody is asked, and never looked up again: the card
		// shows this path and this path runs.
		if !w.CanonicalCommand(r.Argv, r.Program, r.Folder) {
			return false
		}
		r.Method = w.Env
		if f.bool("stdin") {
			r.Method = w.Stdin
		}
		if k.Port != "" || r.Site != "" || r.Submit != "" {
			return false
		}
		r.Vars = f.all("env")
	}
	if k.Op == "run" {
		return len(f.bools) == 0
	}
	if len(argv) == 0 {
		if !w.CanonicalSite(r.Site) || k.Port == "" || f.bool("stdin") || len(f.all("env")) > 0 {
			return false
		}
		k.Port = profileOrPort(k.Port, cwd)
		r.Method = w.Fill
		r.Argv = []string{}
	}
	return true
}

// profileOrPort makes a folder's path whole, and leaves a port as it is.
func profileOrPort(fill, cwd string) string {
	if strings.Contains(fill, "/") && !filepath.IsAbs(fill) {
		return cwd + "/" + strings.TrimPrefix(fill, "./")
	}
	return fill
}

func (k keyArgs) withFields() (keyArgs, bool) {
	r := &k.Plan
	f := k.flags
	if k.Op == "ask" {
		r.Duration = map[string]w.Duration{"15m": w.QuarterHour, "1h": w.Hour, "1d": w.Day}[f.str("for")]
		if r.Duration == 0 {
			return k, false
		}
	} else if k.Op != "use" || f.str("for") != "" {
		return k, false
	}
	for _, raw := range f.all("field") {
		kind, rest, _ := strings.Cut(raw, ":")
		name, label, custom := strings.Cut(rest, ":")
		if !custom {
			label = map[string]string{w.Username: "Username", w.Password: "Password", w.OTP: "One-time code", w.Token: "Token", w.Other: "Other", w.Passkey: "Passkey"}[kind]
		}
		r.Fields = append(r.Fields, w.Field{Kind: kind, Name: name, Label: media.Redact(label)})
	}
	r.Why = media.Redact(r.Why)
	if len(r.Fields) == 0 && r.Method != w.Fill {
		r.Fields = []w.Field{{Name: r.Name, Kind: w.Token, Label: r.Name}}
	}
	k.refused = refusedName(*r)
	return k, k.refused == "" && strings.TrimSpace(r.Why) != "" && validKeyFields(*r)
}

// refusedName is the first variable that no program is given, as one of the
// agent's or as the place of a key.
func refusedName(r w.Request) string {
	for _, v := range r.Vars {
		if name, _, _ := strings.Cut(v, "="); w.NamesProgram(name) {
			return name
		}
	}
	for _, f := range r.Fields {
		if r.Method == w.Env && w.NamesProgram(f.Name) {
			return f.Name
		}
	}
	return ""
}

func validKeyName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for i, c := range name {
		if c != '_' && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (i == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// Reject before local JSON transport can replace invalid UTF-8, changing
// the command between approval and execution.
func validKeyText(args, argv []string, cwd string) bool {
	invalid := func(s string) bool { return !utf8.ValidString(s) }
	return !invalid(cwd) && !slices.ContainsFunc(args, invalid) && !slices.ContainsFunc(argv, invalid)
}

func validKeyFields(r w.Request) bool {
	if len(r.Fields) == 0 || len(r.Fields) > w.MaxFields {
		return false
	}
	for _, f := range r.Fields {
		if f.Kind == w.OTP && (len(r.Fields) != 1 || r.Duration != w.Once) {
			return false
		}
		if f.Kind == w.Passkey && (len(r.Fields) != 1 || r.Duration != w.Once || r.Method != w.Fill || r.Submit != "" || f.Name != "") {
			return false
		}
	}
	return true
}
