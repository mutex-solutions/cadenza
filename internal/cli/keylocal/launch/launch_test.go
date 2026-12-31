//go:build linux || darwin

package launch

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// The copy that becomes a program is this test's own binary here.
func init() {
	if len(os.Args) == 3 && os.Args[1] == "key" && os.Args[2] == EnterArg {
		Enter()
		os.Exit(1)
	}
	if len(os.Args) == 3 && os.Args[1] == "leave" {
		leave(os.Args[2])
	}
	if len(os.Args) == 2 && os.Args[1] == "wait" {
		time.Sleep(10 * time.Minute)
		os.Exit(0)
	}
	if len(os.Args) == 2 && (filepath.Base(os.Args[0]) == "own" || filepath.Base(os.Args[0]) == "sh") {
		interpret(os.Args[1])
	}
}

// ownProgram is a copy of this test program that stands for an interpreter. The
// system's own ones aren't used: a Mac ends a copy of its shell, and tells
// nobody the environment of what it came with.
func ownProgram(t *testing.T, dir string) string {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return file(t, dir, "own", string(b))
}

// interpret does what the last line of a script says: "exit", and a number.
func interpret(script string) {
	b, err := os.ReadFile(script) //nolint:gosec // the test's own script
	if err != nil {
		os.Exit(1)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	code, err := strconv.Atoi(strings.TrimPrefix(lines[len(lines)-1], "exit "))
	if err != nil {
		os.Exit(1)
	}
	os.Exit(code)
}

func TestCallerLaunch(t *testing.T) {
	t.Setenv("PASS", "old")
	dir := t.TempDir()
	for _, method := range []string{keywire.Env, keywire.Stdin} {
		var o, e bytes.Buffer
		running := 0
		script := `read line; printf '%s/%s' "$line" "$PASS"; printf '%s' "$USER_ID" >&2;exit 17`
		want := "hello/.........."
		input := method == keywire.Env
		if method == keywire.Stdin {
			script = `read line;read pass; read extra && exit 4;printf '%s/%s' "$pass" "${PASS-unset}";printf '%s' "$line" >&2;exit 17`
			want = "........../unset"
		}
		a := Action{Plan: keywire.Request{Method: method, Input: input, Fields: []keywire.Field{{Name: "USER_ID"}, {Name: "PASS"}}, Program: "/bin/sh", Argv: []string{"sh", "-c", script}, Folder: dir}, Values: [][]byte{[]byte("user"), []byte("testsecret")}, In: strings.NewReader("hello\n"), Out: &o, Err: &e, Ready: func() bool { return true }, Running: func() { running++ }}
		if code := a.Run().Code; code != 17 || running != 1 || o.String() != want || e.String() != "...." {
			t.Errorf("%s exit %d, starts %d, outputs masked: %t/%t", method, code, running, o.String() == want, e.String() == "....")
		}
		a.Ready = func() bool { return false }
		if a.Run() != (Ending{-1, NotStarted}) || running != 1 {
			t.Error("expired program ran")
		}
		a.Ready = func() bool { return true }
		a.Plan.Argv[2] = "kill -TERM $$"
		if a.Run() != (Ending{143, ByItself}) {
			t.Error("wrong signal exit")
		}
	}
}

func TestHelperCommand(t *testing.T) {
	for _, stop := range []bool{false, true} {
		in, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer in.Close()
		defer writer.Close()
		var out bytes.Buffer
		events := make(chan os.Signal, 1)
		cancel := make(chan struct{})
		dir, err := filepath.EvalSymlinks(t.TempDir()) // a Mac's has two names, and the shell says the real one
		if err != nil {
			t.Fatal(err)
		}
		plan := keywire.Request{Method: keywire.Env, Input: true, Fields: []keywire.Field{{Name: "TOKEN"}}, Vars: []string{"MARK=here"}, Program: "/bin/sh", Folder: dir, Argv: []string{"sh", "-c", `test "$PWD" = "$1" && test "$MARK" = here || exit 9; read line; printf '%s:%s' "$line" "$TOKEN"; exit 17`, "sh", dir}}
		a := Action{Plan: plan, Env: []string{"MARK=other", "TOKEN=old"}, Values: [][]byte{[]byte("testsecret")}, In: in, Out: &out, Err: io.Discard, Ready: func() bool { return true }, Signals: events, Stop: cancel, Running: func() {
			if stop {
				close(cancel)
			} else {
				_, _ = writer.WriteString("hello\n")
			}
		}}
		end := a.Run()
		if stop && end != (Ending{137, Cut}) || !stop && (end != (Ending{17, ByItself}) || out.String() != "hello:..........") {
			t.Fatalf("stop %v: %+v, %q", stop, end, out.String())
		}
	}
}

// Stop ends the wait for output too: nobody may read it any more, or a copy of
// the program goes on writing in a session of its own.
func TestStopDoesNotWaitForOutput(t *testing.T) {
	for name, script := range map[string]string{
		"nobody reads":   `while :; do echo 0123456789abcdef0123456789abcdef; done`,
		"a child writes": `(trap '' HUP; exec setsid sh -c 'while [ -e "$0" ]; do echo x; sleep 0.05; done' "$1") & sleep 0.3`,
	} {
		t.Run(name, func(t *testing.T) {
			alive := t.TempDir() + "/alive"
			if err := os.WriteFile(alive, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			reader, out, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			defer out.Close()
			var to io.Writer = out
			if name == "a child writes" {
				to = io.Discard
			}
			stop, running := make(chan struct{}), make(chan struct{})
			plan := keywire.Request{Method: keywire.Env, Fields: []keywire.Field{{Name: "TOKEN"}}, Program: "/bin/sh", Folder: "/", Argv: []string{"sh", "-c", script, "sh", alive}}
			a := Action{Plan: plan, Values: [][]byte{[]byte("testsecret")}, Out: to, Err: io.Discard, Ready: func() bool { return true }, Signals: make(chan os.Signal), Stop: stop, Running: func() { close(running) }}
			ended := make(chan Ending, 1)
			go func() { ended <- a.Run() }()
			<-running
			time.Sleep(500 * time.Millisecond)
			close(stop)
			select {
			case <-ended:
			case <-time.After(10 * time.Second):
				t.Error("the key is still held after Stop")
			}
			_ = os.Remove(alive)
			_ = reader.Close()
		})
	}
}
