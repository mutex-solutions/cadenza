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
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/guide"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/setup")

// machine is a home folder, config folder and project for setup tests; setup
// needs no server.
type machine struct {
	t   *testing.T
	dir string
	cwd string // relative to dir; "work" unless a test moves
}

func newMachine(t *testing.T) *machine {
	m := &machine{t: t, dir: t.TempDir(), cwd: "work"}
	if err := os.MkdirAll(m.path("work"), 0o700); err != nil {
		t.Fatal(err)
	}
	return m
}

func (m *machine) path(rel string) string { return filepath.Join(m.dir, filepath.FromSlash(rel)) }

// run runs the CLI at version and returns stdout, stderr and the exit code.
func (m *machine) run(version string, args ...string) (string, string, int) {
	m.t.Helper()
	return m.runEnv(nil, version, args...)
}

// runEnv is run with environment variables set.
func (m *machine) runEnv(env map[string]string, version string, args ...string) (string, string, int) {
	m.t.Helper()
	var out, errOut bytes.Buffer
	a := &App{JSON: true, Stdout: &out, Stderr: &errOut, Getenv: func(k string) string { return env[k] }, ConfigDir: m.path("config"),
		Cwd: m.path(m.cwd), Home: m.path("home"), Version: version}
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

func (m *machine) exists(rel string) bool {
	_, err := os.Lstat(m.path(rel))
	return err == nil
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

// Paths setup writes, and what an older CLI left in the user's own files.
const (
	claudeSkill = "home/.claude/skills/cadenza/SKILL.md"
	agentsSkill = "home/.agents/skills/cadenza/SKILL.md"
	userClaude  = "# My rules\nBe nice.\n"
	userAgents  = "Run make check before you push.\n"
	userGemini  = "Answer in English.\n"
	oldBlock    = "\n" + markStart + "\nUse Cadenza. @/old/cadenza.md\n" + markEnd + "\n"
)

// golden compares an installed file with testdata/setup/name, with the guide
// text replaced by a placeholder so only the installed form is pinned.
func golden(t *testing.T, name, got string) {
	t.Helper()
	got = strings.ReplaceAll(got, guide.Body(), "{{guide}}\n")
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
	m.write("home/.gemini/GEMINI.md", userGemini+oldBlock)
	out := m.mustRun("1.2.3", "setup")
	if len(out["installed"].(map[string]any)) != 5 {
		t.Fatalf("setup: %v", out)
	}
	golden(t, "claude-code.SKILL.md", m.read(claudeSkill))
	// Codex, Gemini CLI, OpenCode and DeepSeek Harness all read ~/.agents/skills.
	golden(t, "agents-skills.SKILL.md", m.read(agentsSkill))
	golden(t, "plain.cadenza.md", m.read("config/cadenza.md"))
	// The skills replace the old blocks; the user's own lines stay as they were.
	for rel, want := range map[string]string{"home/.claude/CLAUDE.md": userClaude, "home/.codex/AGENTS.md": userAgents,
		"home/.gemini/GEMINI.md": userGemini} {
		if got := m.read(rel); got != want {
			t.Errorf("%s = %q, want %q", rel, got, want)
		}
	}
}

func TestSetupProjectInstallsInTheWorkingDirectory(t *testing.T) {
	m := newMachine(t)
	m.write("work/AGENTS.md", userAgents+oldBlock)
	m.write("work/GEMINI.md", oldBlock)
	m.mustRun("1.2.3", "setup", "--project")
	if m.read("work/.claude/skills/cadenza/SKILL.md") != guide.SkillFile("1.2.3") ||
		m.read("work/.agents/skills/cadenza/SKILL.md") != guide.SkillFile("1.2.3") {
		t.Error("project skills")
	}
	if got := m.read("work/AGENTS.md"); got != userAgents {
		t.Errorf("project AGENTS.md = %q", got)
	}
	if m.exists("work/GEMINI.md") {
		t.Error("a GEMINI.md that held only the old block is removed")
	}
	if m.exists("home/.claude") {
		t.Error("--project must not touch the home folder")
	}
}

func TestSetupForOpencodeAndDSHUsesTheSharedSkill(t *testing.T) {
	for _, agent := range []string{"opencode", "dsh"} {
		m := newMachine(t)
		out := m.mustRun("1.2.3", "setup", "--agent", agent)
		if got := out["installed"].(map[string]any)[agent]; got != m.path(agentsSkill) {
			t.Errorf("%s: installed at %v", agent, got)
		}
		if m.read(agentsSkill) != guide.SkillFile("1.2.3") || m.exists(claudeSkill) {
			t.Errorf("%s: setup must write the shared skill and nothing for Claude Code", agent)
		}
		if err := os.Remove(m.path(agentsSkill)); err != nil {
			t.Fatal(err)
		}
		check, _, code := m.run("1.2.3", "setup", "--check")
		if code != spec.ExitError || !strings.Contains(check, `"status":"missing","fix":"cadenza setup --agent `+agent+`"`) {
			t.Errorf("%s: check: exit %d %s", agent, code, check)
		}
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
		"home/.agents/skills/cadenza", "config"} {
		st, err := os.Stat(m.path(rel))
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o700 {
			t.Errorf("%s has mode %v; want 0700", rel, st.Mode().Perm())
		}
	}
	if st, _ := os.Stat(m.path(claudeSkill)); st.Mode().Perm() != newFileMode {
		t.Errorf("a new skill has mode %v", st.Mode().Perm())
	}
}

func TestSetupWritesThroughSymlinksAndKeepsModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	m := newMachine(t)
	// Instruction files kept in a dotfiles repository and linked into place.
	m.write("dotfiles/CLAUDE.md", userClaude+oldBlock)
	m.write("dotfiles/GEMINI.md", oldBlock)
	m.write("dotfiles/skill.md", "old skill\n")
	if err := os.Chmod(m.path("dotfiles/CLAUDE.md"), 0o640); err != nil { //nolint:gosec // a mode setup must keep
		t.Fatal(err)
	}
	link := func(target, rel string) {
		if err := os.MkdirAll(filepath.Dir(m.path(rel)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, m.path(rel)); err != nil {
			t.Fatal(err)
		}
	}
	link(m.path("dotfiles/CLAUDE.md"), "home/.claude/CLAUDE.md")
	link(m.path("dotfiles/GEMINI.md"), "home/.gemini/GEMINI.md")
	link(m.path("dotfiles/skill.md"), claudeSkill)
	link("../../../../dotfiles/new-skill.md", agentsSkill) // relative, and its target does not exist yet
	m.mustRun("1.2.3", "setup")
	for _, rel := range []string{"home/.claude/CLAUDE.md", "home/.gemini/GEMINI.md", claudeSkill, agentsSkill} {
		if st, err := os.Lstat(m.path(rel)); err != nil || st.Mode()&fs.ModeSymlink == 0 {
			t.Errorf("%s is no longer a symlink", rel)
		}
	}
	if m.read("dotfiles/CLAUDE.md") != userClaude || m.read("dotfiles/GEMINI.md") != "" {
		t.Error("the old blocks must be removed from the linked files")
	}
	if m.read("dotfiles/skill.md") != guide.SkillFile("1.2.3") || m.read("dotfiles/new-skill.md") != guide.SkillFile("1.2.3") {
		t.Error("the linked skills must be written")
	}
	if st, _ := os.Stat(m.path("dotfiles/CLAUDE.md")); st.Mode().Perm() != 0o640 {
		t.Errorf("an existing file keeps its mode, got %v", st.Mode().Perm())
	}
	if st, _ := os.Stat(m.path("dotfiles/skill.md")); st.Mode().Perm() != 0o600 {
		t.Errorf("an existing skill keeps its mode, got %v", st.Mode().Perm())
	}
	// The refresh after an upgrade writes through the links too.
	m.run("1.3.0", "version")
	if m.read("dotfiles/skill.md") != guide.SkillFile("1.3.0") {
		t.Error("refresh must write through the link")
	}
}

func TestSetupModesAreExclusiveAndAgentsKnown(t *testing.T) {
	m := newMachine(t)
	if out, _, _ := m.run("1.2.3", "setup", "--print"); out != guide.Body() {
		t.Error("setup --print prints the guide")
	}
	for _, args := range [][]string{{"--print", "--check"}, {"--check", "--remove"}, {"--print", "--remove"}} {
		if _, errOut, code := m.run("1.2.3", append([]string{"setup"}, args...)...); code != spec.ExitError ||
			!strings.Contains(errOut, "pass one of them") {
			t.Errorf("setup %v: exit %d %s", args, code, errOut)
		}
	}
	if _, errOut, code := m.run("1.2.3", "setup", "--agent", "vim"); code != spec.ExitError || !strings.Contains(errOut, "claude-code, codex, gemini, opencode, dsh or all") {
		t.Errorf("unknown agent: %d %s", code, errOut)
	}
}

func TestHelpColumnsLineUp(t *testing.T) {
	m := newMachine(t)
	out, _, _ := m.run("1.2.3", "help")
	col := -1
	_, usage, _ := strings.Cut(out, "\nUsage:\n")
	for _, line := range strings.Split(usage, "\n") {
		if !strings.HasPrefix(line, "  cadenza ") {
			continue
		}
		c, ok := commands()[strings.Fields(line)[1]]
		if !ok {
			t.Fatalf("help line for an unknown command: %q", line)
		}
		at := utf8.RuneCountInString(line[:strings.Index(line, firstSentence(c.Summary()))])
		if col == -1 {
			col = at
		}
		if at != col || at < utf8.RuneCountInString("  cadenza "+c.Usage)+2 {
			t.Errorf("help text does not line up: %q", line)
		}
	}
}

func TestRemoveBlockKeepsTheRestOfTheFile(t *testing.T) {
	dir := t.TempDir()
	block := markStart + "\nx\n" + markEnd
	for before, after := range map[string]string{
		"top\n\n" + block + "\n":                           "top\n",
		"top\n\n" + block + "\nbottom\n":                   "top\nbottom\n",
		block + "\nbottom":                                 "bottom",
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
	if err := os.WriteFile(p, []byte(block+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := removeBlock(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Error("a file that held only the block is removed")
	}
}
