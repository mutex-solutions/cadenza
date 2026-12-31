//go:build linux || darwin

package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func TestKeyPlan(t *testing.T) {
	for _, line := range []string{"ask JOB --why work -- /bin/sh", "run JOB --stdin -- /bin/sh", "run JOB --field otp --site https://example.test --fill 8", "use JOB --site http://example.test --fill 8 --field otp --why work", "use JOB --why work --stdin --site https://example.test --fill 8 --field otp", "use JOB --site https://example.test --fill 8 --why work -- /bin/sh", "use JOB --why work --why other -- /bin/sh", "use JOB --why work --field otp:CODE --field token:T -- /bin/sh", "ask JOB --why work --for 15m --field otp:CODE -- /bin/sh", "use JOB --why work -- /bin/sh \xff", "ask JOB --why work --for 15m --site https://example.test --fill 8 --field passkey", "use JOB --why work --site https://example.test --fill 8 --field passkey --submit go", "use JOB --why work --site https://example.test --fill 8 --field passkey:here", "use JOB --why work --site https://example.test --fill 8 --field passkey --field username", "use JOB --why work --field passkey -- /bin/sh", "use JOB --why work --stdin --input -- /bin/sh", "use JOB --why work --input --site https://example.test --fill 8 --field otp", "run JOB --input -- /bin/sh"} {
		if _, ok := parseKey(strings.Fields(line), "/work"); ok {
			t.Errorf("accepted %q", line)
		}
	}
	args, ok := parseKey(strings.Fields("ask JOB --for 15m --field username:name=login:Account --field password --submit go --site https://example.test --fill 1234 --why work"), "/work")
	if folder, ok := parseKey(strings.Fields("use JOB --field otp --site https://example.test --fill ./profile --why work"), "/work"); !ok || folder.Port != "/work/profile" {
		t.Errorf("the profile's folder: %q", folder.Port)
	}
	r := args.Plan
	if !ok || r.Duration != 900 || r.Method != w.Fill || r.Fields[0].Name != "name=login" || r.Fields[1].Name != "" || r.Submit != "go" || args.Port != "1234" {
		t.Error("fill plan")
	}
}

// What a card can't show as it is, the file found through PATH and the folder
// among it, is refused before anybody is asked. Anything else runs as shown.
func TestKeyProgramAndFolderAreWhatTheCardShows(t *testing.T) {
	root := t.TempDir()
	place := func(name string) string {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o700); errors.Is(err, syscall.EILSEQ) && !utf8.ValidString(name) {
			return dir // a Mac has no such names; whoever writes one is refused all the same
		} else if err != nil {
			t.Fatal(err)
		}
		must(t, os.WriteFile(filepath.Join(dir, "tool"), []byte("#!/bin/sh\n"), 0o700)) //nolint:gosec // a program in the test's own folder
		return dir
	}
	parse := func(path, cwd, op string) (keyArgs, bool) {
		t.Setenv("PATH", path)
		return parseKey(strings.Fields(op), cwd)
	}
	good := place("snow 雪")
	for _, op := range []string{"use JOB --why work -- tool", "run JOB -- tool"} {
		if k, ok := parse(good, good, op); !ok || k.Plan.Program != filepath.Join(good, "tool") || k.Plan.Folder != good {
			t.Errorf("%s: %v, %q in %q", op, ok, k.Plan.Program, k.Plan.Folder)
		}
		for _, name := range []string{"d\xffir", "d\u202eir", "d\nir", "d\u200bir"} {
			bad := filepath.Join(root, name)
			if _, e := os.Stat(bad); e != nil {
				bad = place(name)
			}
			if _, ok := parse(bad, good, op); ok {
				t.Errorf("%s: took a program in %q", op, name)
			}
			if _, ok := parse(good, bad, op); ok {
				t.Errorf("%s: took the folder %q", op, name)
			}
		}
	}
}

// The system follows a link before the ".." behind it, so a path that was tidied
// would be another program than the one that was found.
func TestKeyProgramBehindALinkIsTheOneThatWasFound(t *testing.T) {
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "other", "in"), 0o700))
	must(t, os.Symlink("other/in", filepath.Join(dir, "link")))
	for _, name := range []string{"tool", "other/tool"} {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte(name), 0o700)) //nolint:gosec // it is looked at only
	}
	t.Chdir(dir)
	k, ok := parseKey(strings.Fields("use JOB --why work -- link/../tool"), dir)
	if text, err := os.ReadFile(k.Plan.Program); !ok || err != nil || string(text) != "other/tool" {
		t.Errorf("%t, %q holds %q", ok, k.Plan.Program, text)
	}
	if k, _ := parseKey(strings.Fields("use JOB --why work -- ./tool"), dir); k.Plan.Program != filepath.Join(dir, "tool") {
		t.Errorf("%q", k.Plan.Program)
	}
}

func TestKeyPasskeyPlan(t *testing.T) {
	args, ok := parseKey(strings.Fields("use SITE --site https://example.test --fill 8 --field passkey --why work"), "/work")
	if !ok || !args.Plan.IsPasskey() || args.Plan.Fields[0].Label != "Passkey" {
		t.Errorf("plan %+v", args.Plan)
	}
}

// What looks like a key in the words an agent writes is hidden before anything
// is signed.
// What the help says ends is what ends: TestKeyStopEndsTheRunningProgram and
// TestKeyTimeOverEndsTheRunningProgram run it, for a key given once as for one
// for a time. The apps say it in the same words.
func TestKeyHelpAndAppsSayWhatStopEnds(t *testing.T) {
	apps, err := os.ReadFile("../../client/packages/strings/src/screens/agentKeys.ts")
	must(t, err)
	const s = "Running commands end too."
	if !strings.Contains(keyHelp, s) || !strings.Contains(string(apps), s) {
		t.Errorf("the help and the apps don't both say %q", s)
	}
	if strings.Contains(string(apps), "Running commands with a key") {
		t.Error("the apps still tell a key given once from one for a time")
	}
	if in, env := strings.Index(keyHelp, "Use --stdin wherever"), strings.Index(keyHelp, "goes into the variable"); in < 0 || env < in {
		t.Error("the help doesn't name the program's input first")
	}
}

func TestKeyHelpExplainsProgramComparison(t *testing.T) {
	if !strings.Contains(keyHelp, "#!/absolute/interpreter") || !strings.Contains(keyHelp, "#!/usr/bin/env name") || !strings.Contains(keyHelp, "-- INTERPRETER SCRIPT") {
		t.Error("the help doesn't show how to give a script to its interpreter")
	}
	if !strings.Contains(keyHelp, "only the system can change it") {
		t.Error("missing rule for unreadable programs")
	}
	if !strings.Contains(keyHelp, "compared by its size and times only") {
		t.Error("the help doesn't explain when the helper compares size and time")
	}
}

// What the help says of the input, of variables and of files is what the tests of
// those show.
func TestKeyHelpSaysWhatACommandGets(t *testing.T) {
	for _, s := range []string{"A command gets no input from you.", "With --input it does", "Only names of a secret or a login are", "in a container or a sandbox on Linux the key ends with\n  whoever asked", "Elsewhere a running command goes on until it ends, Stop or the end of the time.", "-- env NAME=VALUE PROGRAM", "Without --submit no button is pressed.", "-I hides the packages of pip --user"} {
		if !strings.Contains(keyHelp, s) {
			t.Errorf("the help doesn't say %q", s)
		}
	}
}

func TestKeyWordsHideKeys(t *testing.T) {
	const secret = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	args, ok := parseKey([]string{"use", "JOB", "--why", "push with " + secret, "--field", "token:JOB:Like " + secret, "--", "/bin/sh"}, "/work")
	if !ok || args.Plan.Why != "push with [redacted github-token]" || args.Plan.Fields[0].Label != "Like [redacted github-token]" {
		t.Errorf("why %q, fields %+v", args.Plan.Why, args.Plan.Fields)
	}
}

func TestKeyScope(t *testing.T) {
	plan := w.Request{ID: "kr_one", Method: w.Env, Name: "JOB", Program: "/bin/demo", Argv: []string{"demo", "a b", ""}, Folder: "/work"}
	h := keeper{plan: plan, once: true, values: [][]byte{[]byte(invented)}}
	if _, ok := h.command(plan, false); ok {
		t.Error("Once may not be repeated")
	}
	if _, ok := h.command(plan, true); !ok {
		t.Error("exact automatic launch denied")
	}
	for _, edit := range []func(*w.Request){func(r *w.Request) { r.Argv = []string{"demo", "a", "b"} }, func(r *w.Request) { r.Folder = "/" }, func(r *w.Request) { r.Program = "/bin/other" }, func(r *w.Request) { r.Method = w.Stdin }} {
		r := plan
		edit(&r)
		if _, ok := h.command(r, true); ok {
			t.Error("different launch")
		}
	}
	h.once = false
	for _, edit := range []func(*w.Request){func(r *w.Request) { r.Argv = []string{"demo", invented} }, func(r *w.Request) { r.Folder = "/" + invented }, func(r *w.Request) { r.Program = "/bin/" + invented }} {
		r := plan
		edit(&r)
		if _, ok := h.command(r, false); ok {
			t.Error("sent later command containing a value")
		}
	}
	h.values = append(h.values, []byte("x"))
	s, ok := h.command(plan, false)
	if !ok || s.Argv != nil || s.Folder != "" || s.Program != "" {
		t.Error("short field must omit later command")
	}
	h.plan.Method = w.Fill
	if _, ok := h.command(plan, false); ok {
		t.Error("fill became program")
	}
	if _, ok := h.command(w.Request{Name: plan.Name}, false); !ok {
		t.Error("unmodified fill denied")
	}
}

func TestKeyLockAndSocketOwnership(t *testing.T) {
	dir, e := os.MkdirTemp("", "kc")
	must(t, e)
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "s")
	file, e := lockKey(path)
	if e != nil || file == nil {
		t.Fatal("lock")
	}
	defer file.Close()
	if other, e := lockKey(path); e != nil || other != nil {
		t.Fatalf("second owner: %v, %v", other, e)
	}
	addr := &net.UnixAddr{Name: path, Net: "unix"}
	l, e := net.ListenUnix("unix", addr)
	must(t, e)
	defer l.Close()
	l.SetUnlinkOnClose(false)
	first, e := os.Lstat(path)
	must(t, e)
	caller, e := keyDial(path)
	must(t, e)
	defer caller.Close()
	server, e := l.AcceptUnix()
	must(t, e)
	defer server.Close()
	if !keyPeer(caller) || !keyPeer(server) {
		t.Error("peer not accepted")
	}
	must(t, caller.Close())
	if keyPeer(server) {
		t.Error("caller went away")
	}
	must(t, os.Remove(path))
	replacement, e := net.ListenUnix("unix", addr)
	must(t, e)
	defer replacement.Close()
	removeSocket(path, first)
	_, e = os.Stat(path)
	must(t, e)
}

func TestKeyLogoutInvalidatesEvenImmediateLogin(t *testing.T) {
	a, _, _, _ := newHelpApp(t)
	cfg := &Config{MachineID: "m", Server: "https://example.test"}
	must(t, a.saveConfig(cfg, "original"))
	c := w.Context{Machine: "m", Account: "a", Server: cfg.Server}
	k, e := a.localIdentity(c, "original")
	must(t, e)
	_, e = k.identity.Pair(c)
	must(t, e)
	must(t, a.saveConfig(&Config{Server: "https://second.test", MachineID: "b"}, "new"))
	if !k.loggedIn() {
		t.Fatal("default changed")
	}
	must(t, cmdLogout(t.Context(), a, nil))
	must(t, a.saveConfig(cfg, "original"))
	_, e = a.localIdentity(c, "original")
	must(t, e)
	k.login, e = os.Lstat(k.dir) // Model reuse of the directory number.
	must(t, e)
	if k.loggedIn() {
		t.Error("logout did not revoke")
	}
}

func TestKeyTransferAndWipe(t *testing.T) {
	var b bytes.Buffer
	reply := keyReply{ID: "kr_1", Deadline: time.Minute}
	var got keyReply
	if !keyWrite(&b, reply) || !keyRead(&b, &got) || got.ID != reply.ID || got.Deadline != reply.Deadline {
		t.Fatal("transfer")
	}
	if keyWrite(&b, strings.Repeat("a", 65536)) {
		t.Error("large header")
	}
	var m keyBuffers
	m.allocate(2)
	locked := m.locked
	m.wipe()
	for _, v := range locked {
		if v.Bytes() != nil {
			t.Error("value survived wipe")
		}
	}
}

func TestLaterRunsEndWithTheKeeperReason(t *testing.T) {
	for _, why := range []endedBy{w.Stopped, w.Expired} {
		h := keeper{}
		ctx, end := h.runContext(t.Context())
		h.why = why
		end()
		if !errors.Is(context.Cause(ctx), why) {
			t.Errorf("got %v, want %s", context.Cause(ctx), why)
		}
		if !h.checkDue(2 * time.Second) {
			t.Error("idle helper did not check for Stop")
		}
	}
}

func TestKeyMessageLines(t *testing.T) {
	var out bytes.Buffer
	a := App{Stderr: &out, Stdout: &out}
	for _, line := range []struct{ path, want string }{{"/one/two", "/one/two\n"}, {"/one\ntwo", "/one two\n"}} {
		if err := a.print(line.path); err != nil || out.String() != line.want {
			t.Errorf("folder %q: %v", out.String(), err)
		}
		out.Reset()
	}
	_ = a.keyError("no folder: first\nsecond")
	if got := out.String(); got != "no folder: first\n    second\n" {
		t.Errorf("message %q", got)
	}
}

func TestKeyHelpExplainsExpiry(t *testing.T) {
	if !strings.Contains(keyHelp, "A sign-in that runs out by itself does not end a key it gave.") {
		t.Error("missing the difference between a sign-in ending and a key ending")
	}
}

func TestKeyHelpExplainsLinuxLimits(t *testing.T) {
	if !strings.Contains(keyHelp, "Landlock") || !strings.Contains(keyHelp, "seccomp") {
		t.Error("missing the limits of the comparison on Linux")
	}
}

// The help promises no more than there is: which names are refused is a list,
// and a program can leave the helper's sight on both systems.
func TestKeyHelpPromisesOnlyWhatIsSo(t *testing.T) {
	for _, line := range []string{
		"If your agent is a script, keep it running while it uses the key.",
		"later runs get it too, and your human sees it on the card. Only names of a secret or a login are taken,",
		"A key goes to the command and to every file it uses, and you can change files it uses, and get the key that way:",
		"As a help against mistakes the helper compares some files",
		"It can't know every file. Later runs aren't compared.",
		"For a key that matters, fill a page or use it once",
		"They also end when cadenza can't hear from the server for two minutes whether the key was stopped.",
		"When it asks, it refuses",
		"A command with its --env has 8192 bytes at most, and the whole request 16384, where each quote, backslash, tab and line break counts twice.",
		"--env adds 16 variables at most, --field 8 fields.",
		"512 MB at most, the program too, and 64 MB of settings and git hooks.",
		"On Linux too, once the helper is gone: a program that takes CADENZA_RUN out of its own environment is not found then.",
	} {
		if !strings.Contains(strings.Join(strings.Fields(keyHelp), " "), line) {
			t.Errorf("missing: %s", line)
		}
	}
}

// The help says how long a request really waits.
func TestKeyHelpSaysHowLongToAllow(t *testing.T) {
	line := fmt.Sprintf("Allow %d minutes to answer, %d for a one-time code;", w.AnswerSeconds/60, w.OTPAnswerSeconds/60)
	if !strings.Contains(keyHelp, line) || w.AnswerSeconds%60 != 0 || w.OTPAnswerSeconds%60 != 0 {
		t.Errorf("missing: %s", line)
	}
}

func TestKeyAskWithoutAnAgentSuggestsOneUse(t *testing.T) {
	var out bytes.Buffer
	k := keyAgent{a: &App{Stderr: &out}}
	if err := k.refuse(keyNoTree); err == nil || !strings.Contains(out.String(), "use cadenza key use here") {
		t.Errorf("missing the alternative to ask: %q", out.String())
	}
}
