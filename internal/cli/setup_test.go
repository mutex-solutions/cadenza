package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/guide"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/setup")

// machine is a home folder, config folder and project for setup tests; setup
// needs no server.
type machine struct {
	t   *testing.T
	dir string
}

func newMachine(t *testing.T) *machine {
	m := &machine{t: t, dir: t.TempDir()}
	if err := os.MkdirAll(m.path("work"), 0o700); err != nil {
		t.Fatal(err)
	}
	return m
}

func (m *machine) path(rel string) string { return filepath.Join(m.dir, filepath.FromSlash(rel)) }

// run runs the CLI at version and returns stdout, stderr and the exit code.
func (m *machine) run(version string, args ...string) (string, string, int) {
	m.t.Helper()
	var out, errOut bytes.Buffer
	a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" }, ConfigDir: m.path("config"),
		Cwd: m.path("work"), Home: m.path("home"), Version: version}
	code := a.Run(args)
	return out.String(), errOut.String(), code
}

func (m *machine) mustRun(version string, args ...string) map[string]any {
	m.t.Helper()
	out, errOut, code := m.run(version, args...)
	if code != 0 {
		m.t.Fatalf("cadenza %v: exit %d\n%s%s", args, code, out, errOut)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		m.t.Fatalf("cadenza %v: %q is not JSON", args, out)
	}
	return v
}

func (m *machine) write(rel, text string) {
	m.t.Helper()
	if err := os.MkdirAll(filepath.Dir(m.path(rel)), 0o700); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(m.path(rel), []byte(text), 0o600); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) read(rel string) string {
	m.t.Helper()
	b, err := os.ReadFile(m.path(rel))
	if err != nil {
		m.t.Fatal(err)
	}
	return string(b)
}

// snapshot is every file under the machine's folder with its content and
// modification time.
func (m *machine) snapshot() map[string]string {
	m.t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(m.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p) //nolint:gosec // a file in the test's temp dir
		files[p] = info.ModTime().String() + "\n" + string(b)
		return err
	})
	if err != nil {
		m.t.Fatal(err)
	}
	return files
}

// An older CLI's installs: a block with the guide in the user's own files.
const (
	userClaude = "# My rules\nBe nice.\n"
	userAgents = "Run make check before you push.\n"
	userGemini = "Answer in English.\n"
	oldBlock   = "\n" + markStart + "\nUse Cadenza. @/old/cadenza.md\n" + markEnd + "\n"
)

// golden compares an installed file with testdata/setup/name, with the guide
// text and the temp dir replaced by placeholders so only the form is pinned.
func golden(t *testing.T, name, got string) {
	t.Helper()
	got = strings.ReplaceAll(got, guide.Markdown, "{{guide}}\n")
	path := filepath.Join("testdata", "setup", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/cli -run Golden -update)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the golden file (run go test ./internal/cli -run Golden -update after checking the change):\n%s", name, got)
	}
}

func TestSetupGoldenForEachAgent(t *testing.T) {
	m := newMachine(t)
	m.write("home/.claude/CLAUDE.md", userClaude+oldBlock)
	m.write("home/.codex/AGENTS.md", userAgents+oldBlock)
	m.write("home/.gemini/GEMINI.md", userGemini)
	out := m.mustRun("1.2.3", "setup")
	if len(out["installed"].(map[string]any)) != 3 {
		t.Fatalf("setup: %v", out)
	}
	for name, rel := range map[string]string{
		"claude-code.SKILL.md": "home/.claude/skills/cadenza/SKILL.md",
		"codex.SKILL.md":       "home/.agents/skills/cadenza/SKILL.md",
		"gemini.GEMINI.md":     "home/.gemini/GEMINI.md",
		"plain.cadenza.md":     "config/cadenza.md",
	} {
		golden(t, name, m.read(rel))
	}
	// The skills replace the old blocks; the user's own lines stay as they were.
	if got := m.read("home/.claude/CLAUDE.md"); got != userClaude {
		t.Errorf("CLAUDE.md = %q", got)
	}
	if got := m.read("home/.codex/AGENTS.md"); got != userAgents {
		t.Errorf("AGENTS.md = %q", got)
	}
}

func TestSetupProjectInstallsInTheWorkingDirectory(t *testing.T) {
	m := newMachine(t)
	m.write("work/AGENTS.md", userAgents+oldBlock)
	m.mustRun("1.2.3", "setup", "--project")
	if m.read("work/.claude/skills/cadenza/SKILL.md") != guide.SkillFile("1.2.3") ||
		m.read("work/.agents/skills/cadenza/SKILL.md") != guide.SkillFile("1.2.3") {
		t.Error("project skills")
	}
	if got := m.read("work/GEMINI.md"); got != wrapBlock(guide.File("1.2.3"))+"\n" {
		t.Errorf("project GEMINI.md = %q", got)
	}
	if got := m.read("work/AGENTS.md"); got != userAgents {
		t.Errorf("project AGENTS.md = %q", got)
	}
	if _, err := os.Stat(m.path("home/.claude")); err == nil {
		t.Error("--project must not touch the home folder")
	}
}

func TestSetupTwiceChangesNothing(t *testing.T) {
	m := newMachine(t)
	m.write("home/.gemini/GEMINI.md", userGemini)
	m.mustRun("1.2.3", "setup")
	before := m.snapshot()
	out := m.mustRun("1.2.3", "setup")
	if out["changed_files"] != float64(0) {
		t.Errorf("second setup changed %v files", out["changed_files"])
	}
	after := m.snapshot()
	for p, v := range before {
		if after[p] != v {
			t.Errorf("%s changed", p)
		}
	}
	if len(after) != len(before) {
		t.Errorf("second setup added files: %d, was %d", len(after), len(before))
	}
}

func TestSetupCreatesPrivateFolders(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix permissions")
	}
	m := newMachine(t)
	m.mustRun("1.2.3", "setup")
	for _, rel := range []string{"home/.claude", "home/.claude/skills", "home/.claude/skills/cadenza", "home/.agents",
		"home/.agents/skills/cadenza", "home/.gemini", "config"} {
		st, err := os.Stat(m.path(rel))
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o700 {
			t.Errorf("%s has mode %v; want 0700", rel, st.Mode().Perm())
		}
	}
}

func TestSetupCheckReportsStaleAndMissingCopies(t *testing.T) {
	m := newMachine(t)
	out, _, code := m.run("1.2.3", "setup", "--check")
	if code != spec.ExitError || !strings.Contains(out, `"status":"missing"`) || !strings.Contains(out, `"fix":"cadenza setup"`) {
		t.Fatalf("nothing installed: exit %d %s", code, out)
	}
	m.mustRun("1.2.3", "setup", "--agent", "claude-code")
	if v := m.mustRun("1.2.3", "setup", "--check"); v["ok"] != true {
		t.Fatalf("fresh install: %v", v)
	}
	out, _, code = m.run("1.3.0", "setup", "--check")
	if code != spec.ExitError || !strings.Contains(out, `"status":"stale"`) {
		t.Fatalf("after an upgrade: exit %d %s", code, out)
	}
	m.write("home/.claude/CLAUDE.md", userClaude+oldBlock)
	if err := os.Remove(m.path("home/.claude/skills/cadenza/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	out, _, _ = m.run("1.2.3", "setup", "--check")
	if !strings.Contains(out, `"form":"skill","path":"`+m.path("home/.claude/skills/cadenza/SKILL.md")+`","status":"missing"`) ||
		!strings.Contains(out, `"form":"old block","path":"`+m.path("home/.claude/CLAUDE.md")+`","status":"stale"`) {
		t.Fatalf("deleted skill and old block: %s", out)
	}
}

func TestUpgradeRefreshesInstalledCopiesOnce(t *testing.T) {
	m := newMachine(t)
	m.mustRun("1.2.3", "setup")
	_, errOut, _ := m.run("1.3.0", "version")
	if strings.Count(errOut, "\n") != 1 || !strings.Contains(errOut, "updated the installed agent guide to 1.3.0") {
		t.Fatalf("first run after the upgrade: %q", errOut)
	}
	if m.read("home/.claude/skills/cadenza/SKILL.md") != guide.SkillFile("1.3.0") {
		t.Fatal("skill not refreshed")
	}
	if _, errOut, _ = m.run("1.3.0", "version"); errOut != "" {
		t.Fatalf("second run says %q", errOut)
	}
	if v := m.mustRun("1.3.0", "setup", "--check"); v["ok"] != true {
		t.Fatalf("after refresh: %v", v)
	}
}

func TestUpgradeFromACLIWithoutRecordMovesBlocksToSkills(t *testing.T) {
	m := newMachine(t)
	m.write("config/cadenza.md", "old guide\n")
	m.write("home/.claude/CLAUDE.md", userClaude+oldBlock)
	if _, errOut, _ := m.run("1.3.0", "version"); !strings.Contains(errOut, "updated the installed agent guide") {
		t.Fatalf("no refresh: %q", errOut)
	}
	if m.read("home/.claude/CLAUDE.md") != userClaude || m.read("home/.claude/skills/cadenza/SKILL.md") != guide.SkillFile("1.3.0") {
		t.Fatal("the old block must become a skill")
	}
	if _, err := os.Stat(m.path("home/.gemini")); err == nil {
		t.Fatal("refresh installs only for agents that had the guide")
	}
}

func TestSetupPrintAndUnknownAgent(t *testing.T) {
	m := newMachine(t)
	if out, _, _ := m.run("1.2.3", "setup", "--print"); out != guide.Markdown {
		t.Error("setup --print prints the guide")
	}
	if _, errOut, code := m.run("1.2.3", "setup", "--agent", "vim"); code != spec.ExitError || !strings.Contains(errOut, "claude-code, codex, gemini") {
		t.Errorf("unknown agent: %d %s", code, errOut)
	}
}

func TestMarkedBlocksKeepTheRestOfTheFile(t *testing.T) {
	dir := t.TempDir()
	cases := []struct{ name, before, after string }{
		{"append to a file without a newline", "mine", "mine\n\n" + wrapBlock("new\n") + "\n"},
		{"replace in place", "top\n" + wrapBlock("old\n") + "\nbottom\n", "top\n" + wrapBlock("new\n") + "\nbottom\n"},
		{"new file", "", wrapBlock("new\n") + "\n"},
	}
	for _, c := range cases {
		p := filepath.Join(dir, strings.ReplaceAll(c.name, " ", "-"))
		if c.before != "" {
			if err := os.WriteFile(p, []byte(c.before), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := upsertBlock(p, "new\n"); err != nil {
			t.Fatal(err)
		}
		if got, _ := readIfExists(p); got != c.after {
			t.Errorf("%s: got %q, want %q", c.name, got, c.after)
		}
	}
	for before, after := range map[string]string{
		"top\n\n" + wrapBlock("x\n") + "\n":                "top\n",
		"top\n\n" + wrapBlock("x\n") + "\nbottom\n":        "top\nbottom\n",
		wrapBlock("x\n") + "\nbottom":                      "bottom",
		"no block here\n":                                  "no block here\n",
		"broken " + markStart + " block without its end\n": "broken " + markStart + " block without its end\n",
	} {
		p := filepath.Join(dir, "remove")
		if err := os.WriteFile(p, []byte(before), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := removeBlock(p); err != nil {
			t.Fatal(err)
		}
		if got, _ := readIfExists(p); got != after {
			t.Errorf("remove from %q: got %q, want %q", before, got, after)
		}
	}
	p := filepath.Join(dir, "only-cadenza")
	if _, err := upsertBlock(p, "x\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := removeBlock(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Error("a file that held only the block is removed")
	}
}
