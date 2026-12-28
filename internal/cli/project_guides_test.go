package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectGuideStaysInProject(t *testing.T) {
	const skill = "work/.claude/skills/cadenza/SKILL.md"
	for _, tc := range []struct{ path, action string }{
		{skill, "install"},
		{skill, "refresh"},
		{"work/.claude", "parent"},
		{"work/.claude/settings.json", "hook"},
		{"work/CLAUDE.md", "retired"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			m := newMachine(t)
			args := []string{"setup", "--project", "--agent", "claude-code"}
			if tc.action == "refresh" {
				m.mustRun("1.0.0", args...)
				must(t, os.Remove(m.path(skill)))
			}
			target := "outside/file"
			body := "unchanged"
			switch tc.action {
			case "hook":
				args = append(args, "--plan-check")
				body = "{}"
			case "retired":
				body = userClaude + oldBlock
			case "parent":
				target = "outside"
			}
			m.write("outside/file", body)
			link := m.path(tc.path)
			must(t, os.MkdirAll(filepath.Dir(link), 0o700))
			if err := os.Symlink(m.path(target), link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			if tc.action == "refresh" {
				a := App{Version: "1.1.0"}
				if _, failures := a.refreshInstall(install{Agent: agentClaude, Dir: m.path("work")}); len(failures) == 0 {
					t.Error("refresh accepted link")
				}
			} else if _, _, code := m.run("1.1.0", args...); code == 0 {
				t.Error("setup accepted link")
			}
			if m.read("outside/file") != body || m.exists("outside/skills/cadenza/SKILL.md") {
				t.Error("outside copy changed")
			}
		})
	}
}

func TestProjectGuideLeavesOversizeCopyAlone(t *testing.T) {
	m := newMachine(t)
	const skill = "work/.claude/skills/cadenza/SKILL.md"
	m.write(skill, "old")
	must(t, os.Truncate(m.path(skill), (16<<20)+1))
	if _, _, code := m.run("1.0.0", "setup", "--project", "--agent", "claude-code"); code == 0 {
		t.Fatal("accepted oversized copy")
	}
}
