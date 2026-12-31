package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/caller"
	"github.com/mutex-solutions/cadenza/internal/media"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

var keyHelp = `cadenza key pair | status
  Compare the eight words in your own terminal on each phone and browser.
cadenza key use NAME --why TEXT [--field KIND:VARIABLE[:LABEL]] [--stdin | --input] [--env NAME=VALUE] -- PROGRAM [ARG...]
cadenza key ask NAME --for 15m|1h|1d --why TEXT [same options] -- PROGRAM [ARG...]
cadenza key run NAME -- PROGRAM [ARG...]
  use runs once. ask runs the first command and asks for time for any command.
  Commands run where the key was asked for. run from a sandbox that is stricter than that is refused:
  ask inside the sandbox instead. On a Mac this can't be told: there run leaves the caller's sandbox.
  The person may choose Once instead. Allow ` + strconv.Itoa(w.AnswerSeconds/60) + ` minutes to answer, ` +
	strconv.Itoa(w.OTPAnswerSeconds/60) + ` for a one-time code; background it if needed.
  In a container or a sandbox keep the shell that started it until then: later commands have to come from the same agent.
  If your agent is a script, keep it running while it uses the key. Run ask as a command of its own, not from a program
  or a line of commands that goes on for a few seconds and ends: in a container or a sandbox on Linux the key ends with
  whoever asked, and so do its running commands. Elsewhere a running command goes on until it ends, Stop or the end of the time.
  On Linux the helper can't compare Landlock rules or the contents of seccomp filters within the agent's process tree.
  Use --stdin wherever the program can read a key there: each field is a line of its input. Example:
    cadenza key use TOKEN --stdin --why TEXT -- gh auth login --with-token
  Without --stdin the key goes into the variable NAME, for programs that take nothing else: every other program of
  the same user can read it there while the program runs. Quote "$NAME" inside single-quoted sh -c scripts.
  Programs may keep or reveal values.
  A command gets no input from you. With --input it does, and your human sees that you can send it more to do.
  The program doesn't get your environment, only PATH with the system's folders and its own, HOME, USER, LANG, LC_*,
  TERM, TZ, TMPDIR, XDG_RUNTIME_DIR and CADENZA_RUN, by which cadenza finds what it started. Add another one with
  --env NAME=VALUE: later runs get it too, and your human sees it on the card. Only names of a secret or a login are
  taken, those that end in TOKEN, KEY, SECRET, PASSWORD, PASS or USER, and a few known ones, e.g. HTTPS_PROXY or KUBECONFIG.
  Put any other into the command, your human sees it there: -- env NAME=VALUE PROGRAM [ARG...]
  A command with its --env has ` + strconv.Itoa(w.MaxCommand) + ` bytes at most, and the whole request ` + strconv.Itoa(w.MaxRequest) + `, where each quote, backslash, tab and
  line break counts twice. --env adds ` + strconv.Itoa(w.MaxVars) + ` variables at most, --field ` + strconv.Itoa(w.MaxFields) + ` fields.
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
  Ask for otp alone with use. Filled is not signed in.
  Without --submit no button is pressed. --submit presses the button of a POST form that goes to the same site.
  It says submitted only where the browser was seen to send the form there. What the page itself sends, and where to, can't be stopped.
  A site that takes only a passkey: use NAME --site ORIGIN --fill PROFILE --field passkey --why TEXT.
  Nothing is filled: your human signs in at that browser and says so. Then look at the page again.
  ask --for also works for a site. Repeat the same plan in that tab with cadenza key run NAME.
  A sign-in that runs out by itself does not end a key it gave.
  After Stop, or when the time is over, nothing new starts. Running commands end too.
  They also end when cadenza can't hear from the server for two minutes whether the key was stopped.
  So does what they started, also in the background; after use it ends with the command.
  On a Mac a process that cut every tie to its command can be missed.
  On Linux too, once the helper is gone: a program that takes CADENZA_RUN out of its own environment is not found then.
  To run a script directly, use #!/absolute/interpreter, with one option at most, or #!/usr/bin/env name on its first
  line. The name has to be in the program's PATH, see above, and has to be one that runs the file it is given: a shell,
  python, node, perl, ruby or php. Otherwise use -- INTERPRETER SCRIPT, for awk, sed and make with -f before SCRIPT.
  Before a script that an interpreter is given only a few options are known, such as sh -eu, python3 -u or perl -w; the
  script has to be there. Code in the command itself works: sh -c, python3 -Ic, node -e. A module of python: python3 -Im NAME,
  so that nothing is taken from the folder or the home. -I hides the packages of pip --user: use one of those in a script.
  When it asks, it refuses a program or script to run that can't be read, unless only the system can change it, and any
  word before the program that it doesn't know, for that could change what starts or where: env with an option or PATH=.
  Go to the folder first. Start the program itself, or through env, nice, nohup or timeout: a key can't be used through
  sudo, xargs, time and the like. Commands of a later run aren't looked at.
  A key goes to the command and to every file it uses, and you can change files it uses, and get the key that way: a yes
  to "make" is a yes to whatever the Makefile says. Your human sees that on the card. As a help against mistakes the
  helper compares some files just before the first command starts, and refuses if one is another than when your human
  was asked: the program and what runs it, its folder, files named in the command and well-known settings of the folder
  and the home. It can't know every file. Later runs aren't compared.
  It reads 512 MB at most, the program too, and 64 MB of settings and git hooks. Where there is more, nothing is asked.
  A file larger than 256 MB is compared by its size and times only.
  For a key that matters, fill a page or use it once: a key for a time serves any command.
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
		return a.keyError(k.refused)
	}
	if !ok {
		return a.keyError(checkCommand)
	}
	k.Above = a.keys.above
	return a.handleKey(ctx, k)
}

type keyArgs struct {
	tooLong  bool
	Op, Port string // Port is also the folder of the browser's profile
	Unlocked bool   // go on where memory can't be locked and the swap is readable
	Plan     w.Request
	flags    *flags
	refused  string       // why no program is given one of the variables
	Above    caller.Above // of ask for a time: whose key it is to be
}

const (
	refusedField    = "No program gets a key in a variable named %s: it decides what the program loads or runs. Choose another name."
	refusedVariable = "--env can't add %s. It takes names of a secret or a login, such as API_TOKEN, SSH_KEY or DB_USER, and how to reach the network, such as HTTPS_PROXY. If the program needs it, put it into the command, where your human sees it: -- env %s=VALUE PROGRAM [ARG...]"
	refusedProgram  = "--env can't add %s: it decides what the program loads or runs, and the card can't show that. Leave it out."
)

// Which part of a request nobody can be asked about.
const (
	tooManyVariables = "--env can add %d variables at most, and these are %d. Your human was not asked."
	tooManyFields    = "A request can have %d fields at most, and these are %d. Your human was not asked. Ask for the rest with another NAME."
	unfitAgent       = "This agent's name can't stand on the card: it needs a letter that shows, and can have %d bytes at most. Your human was not asked. Give another with --session ID --agent-name NAME."
	unfitLabel       = "A label of --field can't stand on the card: it needs a letter that shows, and can have %d bytes at most. Your human was not asked."
	tooLongRequest   = "The whole request can have %d bytes at most, with the paths of the program and its folder. Each quote, backslash, tab and line break of the command and its variables counts twice there. Your human was not asked. Shorten them and try again."
)

// overfull says of which part a request has more than it can hold.
func overfull(r w.Request) string {
	if n := len(r.Vars); n > w.MaxVars {
		return fmt.Sprintf(tooManyVariables, w.MaxVars, n)
	}
	if n := len(r.Fields); n > w.MaxFields {
		return fmt.Sprintf(tooManyFields, w.MaxFields, n)
	}
	return ""
}

// whyUnfit says which part of a request that can't be written is to blame, ""
// where that is the command or the reason.
func whyUnfit(r w.Request, err error) string {
	if errors.Is(err, w.ErrTooLong) {
		return fmt.Sprintf(tooLongRequest, w.MaxRequest)
	}
	if !w.ShownText(r.Agent, w.MaxSays) {
		return fmt.Sprintf(unfitAgent, w.MaxSays)
	}
	if slices.ContainsFunc(r.Fields, func(f w.Field) bool { return !w.ShownText(f.Label, w.MaxLabel) }) {
		return fmt.Sprintf(unfitLabel, w.MaxLabel)
	}
	return ""
}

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
	f, e := parseFlags("key", args, []string{"why", "for", "site", "fill", "field", "submit", "env"}, []string{"stdin", "unlocked", "input"})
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
		if k.Port != "" || r.Site != "" || r.Submit != "" || !k.program(argv, cwd) {
			return false
		}
	}
	if k.Op == "run" {
		return len(f.bools) == 0
	}
	if len(argv) == 0 {
		if !w.CanonicalSite(r.Site) || k.Port == "" || f.bool("stdin") || f.bool("input") || len(f.all("env")) > 0 {
			return false
		}
		k.Port = profileOrPort(k.Port, cwd)
		r.Method = w.Fill
		r.Argv = []string{}
	}
	return true
}

// program is found before anybody is asked, and never looked up again: the card
// shows this path and this path runs.
func (k *keyArgs) program(argv []string, cwd string) bool {
	path, e := exec.LookPath(argv[0])
	if e != nil {
		return false
	}
	if !filepath.IsAbs(path) { // not tidied: the system follows a link before the ".." behind it
		path = strings.TrimSuffix(cwd, "/") + "/" + strings.TrimPrefix(path, "./")
	}
	r := &k.Plan
	r.Argv, r.Program, r.Folder, r.Vars = argv, path, cwd, k.flags.all("env")
	r.Method, r.Input = w.Env, k.flags.bool("input")
	if k.flags.bool("stdin") {
		r.Method = w.Stdin // the key is its input then, and nothing else
	}
	return w.CanonicalCommand(argv, path, cwd) && (r.Method == w.Env || !r.Input)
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
	k.refused = cmp.Or(overfull(*r), refusedVariables(*r))
	return k, k.refused == "" && strings.TrimSpace(r.Why) != "" && validKeyFields(*r)
}

// refusedVariables is what the agent hears of the first variable that no
// program is given, as one of its own or as the place of a key.
func refusedVariables(r w.Request) string {
	for _, v := range r.Vars {
		name, _, _ := strings.Cut(v, "=")
		if w.NamesProgram(name) {
			return fmt.Sprintf(refusedProgram, name)
		}
		if !w.NameMayBeAdded(name) {
			return fmt.Sprintf(refusedVariable, name, name)
		}
	}
	for _, f := range r.Fields {
		if r.Method == w.Env && w.NamesProgram(f.Name) {
			return fmt.Sprintf(refusedField, f.Name)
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
