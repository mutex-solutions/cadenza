package cli

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// treeProgram is a program that isn't a shell and starts others: an editor, an
// agent or a session that takes in what lost its parent.
type treeProgram struct {
	Collects bool
	Do       []treeStep
}

type treeStep struct {
	Line    []string
	Session bool // in one of its own
	Away    bool // the next step doesn't wait for it, but the program does
}

func (p treeProgram) line(t *testing.T) []string {
	t.Helper()
	b, err := json.Marshal(p)
	must(t, err)
	return []string{os.Args[0], "-test.run=^TestKeyTreeProgram$", "--", string(b)}
}

func do(line ...string) treeStep { return treeStep{Line: line} }

func TestKeyTreeProgram(t *testing.T) {
	if os.Getenv("CADENZA_TEST_KEY_CHILD") != "yes" || flag.NArg() != 1 {
		return
	}
	var p treeProgram
	must(t, json.Unmarshal([]byte(flag.Arg(0)), &p))
	if p.Collects {
		must(t, unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0))
	}
	var away []*exec.Cmd
	for _, s := range p.Do {
		cmd := exec.Command(s.Line[0], s.Line[1:]...) //nolint:gosec // lines of the test
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: s.Session}
		must(t, cmd.Start())
		if s.Away {
			away = append(away, cmd)
		} else {
			_ = cmd.Wait()
		}
	}
	for _, cmd := range away {
		_ = cmd.Wait()
	}
	os.Exit(0)
}

const treeKey = `key() { "$KEY" -test.run='^TestKeyCallerProcess$' -- key "$@"; }; ask() { key ask TOKEN --for 15m --why read -- /bin/true; }; `

type treeTest struct {
	*keyFixture
	t   *testing.T
	run keyRunner
	dir string
}

// newTree is where every program has the same filter, so that only the tree of
// the programs says who may run something with the key.
func newTree(t *testing.T, pipes ...string) treeTest {
	t.Helper()
	f, run, _ := newKeyRunner(t)
	dir := t.TempDir()
	f.duration = 900
	f.env = []string{"CADENZA_TEST_KEY_SHUT=seccomp", "KEY=" + os.Args[0], "D=" + dir}
	for _, name := range pipes {
		must(t, unix.Mkfifo(filepath.Join(dir, name), 0o600))
	}
	return treeTest{f, t, run, dir}
}

// under gives what the programs below p say.
func (tt treeTest) under(p treeProgram) string {
	tt.t.Helper()
	tt.wrap = p.line(tt.t)
	defer func() { tt.wrap = nil }()
	// p leaves out what is added to its line.
	tt.wrap = append([]string{"/bin/sh", "-c", `"$0" "$1" "$2" "$3"; exit 0`}, tt.wrap...)
	return tt.run(0, "ignored")
}

func (tt treeTest) wasAsked() bool { tt.Lock(); defer tt.Unlock(); return tt.plan.ID != "" }

// An agent may be a shell itself. What started it, an editor, may have started
// other agents too: the key isn't theirs.
func TestKeyForATimeIsOfTheScriptThatAsked(t *testing.T) {
	text := treeKey + `ask; key run TOKEN -- /bin/sh -c 'echo right'; echo > "$D/ready"; read x < "$D/go"`
	for name, agent := range map[string]func(tt treeTest) []string{
		"a program": func(tt treeTest) []string {
			return treeProgram{Do: []treeStep{
				do("/bin/sh", "-c", treeKey+"ask; exit 0"), do("/bin/sh", "-c", treeKey+`key run TOKEN -- /bin/sh -c 'echo right'`),
				do("/bin/sh", "-c", `echo > "$D/ready"; read x < "$D/go"`),
			}}.line(tt.t)
		},
		"a script": func(tt treeTest) []string {
			file := filepath.Join(tt.dir, "agent.sh")
			must(tt.t, os.WriteFile(file, []byte(text), 0o600))
			return []string{"/bin/sh", file}
		},
		"a shell with its commands": func(treeTest) []string { return []string{"/bin/sh", "-c", text} },
	} {
		t.Run(name, func(t *testing.T) {
			tt := newTree(t, "ready", "go")
			got := tt.under(treeProgram{Do: []treeStep{
				{Line: agent(tt), Away: true},
				do("/bin/sh", "-c", `read x < "$D/ready"`),
				do(treeProgram{Do: []treeStep{do("/bin/sh", "-c", treeKey+`key run TOKEN -- /bin/sh -c 'echo wrong'`)}}.line(t)...),
				do("/bin/sh", "-c", `echo > "$D/go"`),
			}})
			if !strings.Contains(got, "\nright\n") || strings.Contains(got, "\nwrong\n") || strings.Count(got, "no key: sandbox") != 1 {
				t.Errorf("%q", got)
			}
		})
	}
}

// ask may go on in the background. The shell it was started in ends while
// ask talks to the server, and ask gets another parent: the agent stays who it was.
func TestKeyAskedForInTheBackgroundIsTheAgents(t *testing.T) {
	backgroundAsk(t, false)
}

// Agents start each command in a session of its own, without a terminal: its
// shell ends with the command, and the key belongs to the agent above it.
func TestKeyGoesPastAShellOfASessionWithoutATerminal(t *testing.T) {
	backgroundAsk(t, true)
}

func backgroundAsk(t *testing.T, session bool) {
	tt := newTree(t, "called", "gone", "done")
	tt.Lock()
	tt.called = func() { // the first call is answered once the shell is gone
		tt.called = nil
		must(t, os.WriteFile(filepath.Join(tt.dir, "called"), []byte("\n"), 0))
		_, err := os.ReadFile(filepath.Join(tt.dir, "gone"))
		must(t, err)
	}
	tt.Unlock()
	agent := treeProgram{Do: []treeStep{
		{Line: []string{"/bin/sh", "-c", treeKey + `(ask > "$D/said" 2>&1; echo > "$D/done") & read x < "$D/called"`}, Session: session},
		do("/bin/sh", "-c", treeKey+`echo > "$D/gone"; read x < "$D/done"; cat "$D/said"; key run TOKEN -- /bin/sh -c 'echo right'`),
	}}
	got := tt.under(treeProgram{Collects: true, Do: []treeStep{
		do(agent.line(t)...),
		do(treeProgram{Do: []treeStep{do("/bin/sh", "-c", treeKey+`key run TOKEN -- /bin/sh -c 'echo wrong'`)}}.line(t)...),
	}})
	if !strings.Contains(got, "\nright\n") || strings.Contains(got, "\nwrong\n") || strings.Count(got, "no key: lost. The program that asked") != 1 { // the agent has ended by then
		t.Errorf("%q", got)
	}
}

// Where the shell is gone before ask can look, whoever took ask in isn't taken
// for the agent. That shows before the person is asked.
func TestKeyAskThatLostItsShellIsNotAsked(t *testing.T) {
	tt := newTree(t, "said")
	got := tt.under(treeProgram{Collects: true, Do: []treeStep{
		// The pipe opens only once this shell is gone.
		{Line: []string{"/bin/sh", "-c", treeKey + `ask > "$D/said" 2>&1 &`}, Session: true},
		do("/bin/sh", "-c", `cat "$D/said"`),
	}})
	if tt.wasAsked() || !strings.Contains(got, "no key: sandbox.") || !strings.Contains(got, "keep the shell") {
		t.Errorf("asked %t, %q", tt.wasAsked(), got)
	}
}

// A program that only asked and then ended leaves a key that nobody can use: its
// request ends, and the agent hears how to ask.
func TestKeyWhoseAskerIsGoneEnds(t *testing.T) {
	tt := newTree(t)
	helper := treeProgram{Do: []treeStep{do("/bin/sh", "-c", treeKey+"ask; exit 0")}}
	got := tt.under(treeProgram{Do: []treeStep{
		do(helper.line(t)...),
		do("/bin/sh", "-c", treeKey+`key run TOKEN -- /bin/sh -c 'echo wrong'; key run TOKEN -- /bin/sh -c 'echo wrong'`),
	}})
	if strings.Contains(got, "\nwrong\n") || strings.Count(got, "no key: lost. The program that asked") != 2 || strings.Count(got, "with ask as a command of its own") != 2 {
		t.Errorf("%q", got)
	}
	tt.Lock()
	defer tt.Unlock()
	if !slices.Equal(tt.ends, []string{w.EndLost}) {
		t.Errorf("ends %q", tt.ends)
	}
}

// What only starts ask for the agent isn't the agent.
func TestKeyAskedForThroughAnotherProgramIsTheAgents(t *testing.T) {
	for name, wrap := range map[string][]string{
		"itself":           nil,
		"timeout":          {"timeout", "100"},
		"nice":             {"nice", "-n", "1"},
		"a shell":          {"/bin/sh", "-c", `"$0" "$@"; exit $?`},
		"both":             {"/bin/sh", "-c", `timeout 100 "$0" "$@"; exit $?`},
		"a shell's script": {"/bin/sh", "script"},
	} {
		t.Run(name, func(t *testing.T) {
			tt := newTree(t)
			if name == "a shell's script" {
				wrap[1] = filepath.Join(tt.dir, "script")
				must(t, os.WriteFile(wrap[1], []byte(`"$@"; exit $?`), 0o600))
			}
			tt.wrap = wrap
			tt.run(0, "ask", "TOKEN", "--for", "15m", "--why", "read", "--", "/bin/true")
			tt.wrap = nil
			tt.run(7, "run", "TOKEN", "--", "/bin/sh", "-c", "exit 7")
		})
	}
}

// An agent that lets nobody look at it, and one whose program does many jobs.
func TestKeyAskedForByAProgramThatSaysLittle(t *testing.T) {
	ask := []string{"ask", "TOKEN", "--for", "15m", "--why", "read", "--", "/bin/true"}
	t.Run("shut", func(t *testing.T) {
		tt := newTree(t)
		must(t, unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0))
		defer asAnAgent()
		tt.run(0, ask...)
		tt.run(7, "run", "TOKEN", "--", "/bin/sh", "-c", "exit 7")
	})
	t.Run("busybox", func(t *testing.T) {
		tt := newTree(t)
		sh, err := os.ReadFile("/bin/sh")
		must(t, err)
		file := filepath.Join(tt.dir, "busybox")
		must(t, os.WriteFile(file, sh, 0o700)) //nolint:gosec // it has to run
		tt.wrap = []string{file, "-c", `"$0" "$@"; exit $?`}
		tt.run(0, ask...)
	})
}
