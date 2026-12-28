package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/guide"
)

// A project may name one instruction file by another and share one skills
// folder between agents: setup follows such links while they stay inside it.
func TestProjectLinksInsideTheProjectWork(t *testing.T) {
	m := newMachine(t)
	m.write("work/AGENTS.md", userAgents+oldBlock)
	must(t, os.MkdirAll(m.path("work/.agents/skills"), 0o700))
	must(t, os.MkdirAll(m.path("work/.claude"), 0o700))
	if err := os.Symlink("AGENTS.md", m.path("work/CLAUDE.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	must(t, os.Symlink(filepath.Join("..", ".agents", "skills"), m.path("work/.claude/skills")))
	args := []string{"setup", "--project", "--agent", "claude-code"}
	m.mustRun("1.1.0", args...)
	if m.read("work/AGENTS.md") != userAgents || m.read("work/.agents/skills/cadenza/SKILL.md") != guide.SkillFile("1.1.0") {
		t.Error("setup did not write through the project's links")
	}
	for _, rel := range []string{"work/CLAUDE.md", "work/.claude/skills"} {
		if st, err := os.Lstat(m.path(rel)); err != nil || st.Mode()&fs.ModeSymlink == 0 {
			t.Errorf("%s is no longer a link", rel)
		}
	}
	if _, errOut, code := m.run("1.1.0", "setup", "--check"); code != 0 {
		t.Errorf("check failed: %s", errOut)
	}
	m.mustRun("1.1.0", append(args, "--remove")...)
}

// A link inside the project that leads on to a file outside it is refused.
func TestProjectLinkChainMayNotLeave(t *testing.T) {
	m := newMachine(t)
	m.write("outside/file", userClaude+oldBlock)
	if err := os.Symlink(filepath.Join("..", "outside", "file"), m.path("work/inner")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	must(t, os.Symlink("inner", m.path("work/CLAUDE.md")))
	must(t, os.Symlink("nowhere", m.path("work/GEMINI.md")))
	for _, agent := range []string{"claude-code", "gemini"} {
		if _, _, code := m.run("1.1.0", "setup", "--project", "--agent", agent); code == 0 {
			t.Errorf("setup for %s accepted a link that leaves the project or leads nowhere", agent)
		}
	}
	if m.read("outside/file") != userClaude+oldBlock {
		t.Error("outside copy changed")
	}
}
