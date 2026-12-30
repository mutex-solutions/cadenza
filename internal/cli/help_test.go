package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func newHelpApp(t *testing.T) (*App, *bytes.Buffer, *bytes.Buffer, string) {
	t.Helper()
	dir := t.TempDir()
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	a := &App{Stdin: strings.NewReader(""), Stdout: stdout, Stderr: stderr, Getenv: func(string) string { return "" },
		ConfigDir: filepath.Join(dir, "config"), Cwd: dir, Home: dir, Version: "0.1.0", Hostname: "vm"}
	return a, stdout, stderr, dir
}

func TestCommandHelpNeverChangesDisk(t *testing.T) {
	configFiles := map[string]string{
		"config.json":      "{}\n",
		"machine.key":      "secret\n",
		"sessions/s1.json": "{}\n",
	}
	for _, flag := range []string{"--help", "-h"} {
		t.Run(flag, func(t *testing.T) {
			a, stdout, stderr, dir := newHelpApp(t)
			cfgDir := filepath.Join(dir, "config")
			if err := os.MkdirAll(filepath.Join(cfgDir, "sessions"), 0o700); err != nil {
				t.Fatal(err)
			}
			for name, body := range configFiles {
				p := filepath.Join(cfgDir, filepath.FromSlash(name))
				if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if code := a.Run([]string{"logout", flag}); code != 0 {
				t.Fatalf("logout %s: exit %d, stderr %s", flag, code, stderr.String())
			}
			if stderr.Len() != 0 {
				t.Fatalf("logout %s wrote stderr: %s", flag, stderr.String())
			}
			out := stdout.String()
			for _, want := range []string{"cadenza logout", "Usage:", "Flags:", "Exit codes:"} {
				if !strings.Contains(out, want) {
					t.Errorf("logout %s help lacks %q:\n%s", flag, want, out)
				}
			}
			for name, body := range configFiles {
				p := filepath.Join(cfgDir, filepath.FromSlash(name))
				got, err := os.ReadFile(p)
				if err != nil || string(got) != body {
					t.Errorf("logout %s changed %s: %q, %v", flag, name, got, err)
				}
			}
		})
	}
}

func TestAskHelpIsPerCommand(t *testing.T) {
	a, stdout, stderr, _ := newHelpApp(t)
	if code := a.Run([]string{"ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "--help"}); code != 0 {
		t.Fatalf("ask --help: exit %d, stderr %s", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("ask --help wrote stderr: %s", stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"older servers reuse only open questions", "cadenza inbox --no-ack",
		"cadenza ask", "Usage:", "--choice VALUE", "Example:",
		`ask "Delete tests/legacy.test.js?"`, "Exit codes:", "0  done", "the id of the post the question is about",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("ask help lacks %q:\n%s", want, out)
		}
	}
}

// The guide has no room for how to name a place, so the help says it.
func TestPostHelpSaysWhereAQuestionShows(t *testing.T) {
	a, stdout, _, _ := newHelpApp(t)
	if code := a.Run([]string{"post", "--help"}); code != 0 {
		t.Fatalf("post --help: exit %d", code)
	}
	out := strings.Join(strings.Fields(stdout.String()), " ")
	for _, want := range []string{"Ask at the page or block", `its place with "at"`, "2:part", "file:2", `"page"`, "shows at the top"} {
		if !strings.Contains(out, want) {
			t.Errorf("post help lacks %q:\n%s", want, out)
		}
	}
}

func TestHelpSubcommandPrintsCommandHelp(t *testing.T) {
	a, stdout, stderr, _ := newHelpApp(t)
	if code := a.Run([]string{"help", "share"}); code != 0 {
		t.Fatalf("help share: exit %d, stderr %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"cadenza share", "Usage:", "--to-person VALUE", "Example:", `share t_123 --to <host>`, "Exit codes:", "--sync",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("help share lacks %q:\n%s", want, out)
		}
	}
	// Both forms print the same command help.
	a2, stdout2, _, _ := newHelpApp(t)
	if code := a2.Run([]string{"share", "-h"}); code != 0 || stdout2.String() != out {
		t.Fatalf("share -h differs from help share (exit %d):\n%s", code, stdout2.String())
	}
}

func TestHelpForHelp(t *testing.T) {
	a, stdout, stderr, _ := newHelpApp(t)
	if code := a.Run([]string{"help", "help"}); code != 0 {
		t.Fatalf("help help: exit %d, stderr %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"cadenza help", "Usage:", "cadenza help [command]", "Example:", "cadenza help share", "Exit codes:"} {
		if !strings.Contains(out, want) {
			t.Errorf("help help lacks %q:\n%s", want, out)
		}
	}
}

// "-h" as a flag value or as positional text is data, not a help request.
func TestDashHAsValueOrTextIsData(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>x"))
	show := w.mustRun("post", "--title", "-h", "a.html")
	view, _ := w.Library.ThreadView(context.Background(), w.owner, show["thread"].(string))
	if view.Thread.Title != "-h" {
		t.Fatalf("post title = %q, want -h", view.Thread.Title)
	}
	rep, err := w.Library.AddReply(context.Background(), w.owner, library.ReplyInput{PostID: show["post"].(string),
		Kind: spec.ReplyComment, Text: "move left", Spot: &library.Spot{X: 0.1, Y: 0.2}})
	if err != nil {
		t.Fatal(err)
	}
	if out := w.mustRun("reply", rep.ReplyID, "-h"); out["ok"] != true {
		t.Fatalf("reply -h = %v", out)
	}
	view, _ = w.Library.ThreadView(context.Background(), w.owner, show["thread"].(string))
	if view.Replies[0].AgentReply != "-h" {
		t.Fatalf("agent reply = %q, want -h", view.Replies[0].AgentReply)
	}
}

// Share gives an artifact in two ways, and the help calls them what the apps
// do: publish a public page, send a copy.
func TestShareHelpUsesTheWordsOfTheApps(t *testing.T) {
	for command, wants := range map[string][]string{
		"share": {"Publish a public page, or send a copy", "publish a public page on this host", "send a copy to this person"},
		"hosts": {"Where public pages go"},
		"wait":  {"a publish or send request (pr_…)"},
	} {
		a, stdout, stderr, _ := newHelpApp(t)
		if code := a.Run([]string{command, "--help"}); code != 0 {
			t.Fatalf("%s --help: exit %d, stderr %s", command, code, stderr.String())
		}
		out := strings.Join(strings.Fields(stdout.String()), " ")
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("%s help lacks %q:\n%s", command, want, out)
			}
		}
		for _, old := range []string{"public copy", "public copies", "public link", "share request"} {
			if strings.Contains(strings.ToLower(out), old) {
				t.Errorf("%s help still says %q:\n%s", command, old, out)
			}
		}
	}
}
