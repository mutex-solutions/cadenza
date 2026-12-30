package cli

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/guide"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestSetupCheckReportsStaleAndMissingCopies(t *testing.T) {
	m := newMachine(t)
	out, _, code := m.run("1.2.3", "setup", "--check")
	if code != spec.ExitError || !strings.Contains(out, `"status":"missing"`) || !strings.Contains(out, `"fixes":["cadenza setup"]`) {
		t.Fatalf("nothing installed: exit %d %s", code, out)
	}
	m.mustRun("1.2.3", "setup", "--agent", "claude-code")
	if v := m.mustRun("1.2.3", "setup", "--check"); v["ok"] != true {
		t.Fatalf("fresh install: %v", v)
	}
	out, _, code = m.run("1.3.0", "setup", "--check")
	if code != spec.ExitError || !strings.Contains(out, `"status":"stale"`) || !strings.Contains(out, "cadenza setup --agent claude-code") {
		t.Fatalf("after an upgrade: exit %d %s", code, out)
	}
	m.write("home/.claude/CLAUDE.md", userClaude+oldBlock)
	if err := os.Remove(m.path(claudeSkill)); err != nil {
		t.Fatal(err)
	}
	out, _, _ = m.run("1.2.3", "setup", "--check")
	if !strings.Contains(out, `"form":"skill","path":"`+inJSON(m.path(claudeSkill))+`","status":"missing"`) ||
		!strings.Contains(out, `"form":"old block","path":"`+inJSON(m.path("home/.claude/CLAUDE.md"))+`","status":"stale"`) ||
		!strings.Contains(out, "cadenza setup --remove") {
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
	if m.read(claudeSkill) != guide.SkillFile("1.3.0") || m.read(agentsSkill) != guide.SkillFile("1.3.0") {
		t.Fatal("skills not refreshed")
	}
	if _, errOut, _ = m.run("1.3.0", "version"); errOut != "" {
		t.Fatalf("second run says %q", errOut)
	}
	if v := m.mustRun("1.3.0", "setup", "--check"); v["ok"] != true {
		t.Fatalf("after refresh: %v", v)
	}
	// An older CLI run afterwards never rewrites the copies back.
	if _, errOut, _ = m.run("1.2.0", "version"); errOut != "" || m.read(claudeSkill) != guide.SkillFile("1.3.0") {
		t.Fatalf("downgrade refreshed: %q", errOut)
	}
}

// `cadenza upgrade` runs the new binary's version to probe it; that run must
// leave the guides alone, so a rollback finds them as they were.
func TestTheUpgradeProbeLeavesGuidesAlone(t *testing.T) {
	m := newMachine(t)
	m.mustRun("1.2.3", "setup")
	if _, errOut, code := m.runEnv(map[string]string{"CADENZA_NO_GUIDE_REFRESH": "1"}, "1.3.0", "version"); code != 0 || errOut != "" {
		t.Fatalf("probe: %d %q", code, errOut)
	}
	if m.read(claudeSkill) != guide.SkillFile("1.2.3") {
		t.Fatal("the probe refreshed the guide")
	}
}

func TestRefreshNeverRecreatesADeletedCopy(t *testing.T) {
	m := newMachine(t)
	m.mustRun("1.2.3", "setup")
	if err := os.Remove(m.path(claudeSkill)); err != nil {
		t.Fatal(err)
	}
	m.run("1.3.0", "version")
	if m.exists(claudeSkill) {
		t.Fatal("the refresh recreated a skill the user deleted")
	}
	out, _, code := m.run("1.3.0", "setup", "--check")
	if code != spec.ExitError || !strings.Contains(out, `"status":"missing","fix":"cadenza setup --agent claude-code"`) {
		t.Fatalf("check: %s", out)
	}
	m.mustRun("1.3.0", "setup", "--agent", "claude-code")
	if m.read(claudeSkill) != guide.SkillFile("1.3.0") {
		t.Fatal("an explicit setup recreates it")
	}
}

func TestProjectCopiesRefreshOnlyInsideTheProject(t *testing.T) {
	m := newMachine(t)
	m.mustRun("1.2.3", "setup", "--project", "--agent", "codex")
	m.write("elsewhere/x", "")
	m.cwd = "elsewhere"
	m.run("1.3.0", "version")
	if m.read("work/.agents/skills/cadenza/SKILL.md") != guide.SkillFile("1.2.3") {
		t.Fatal("a project copy was refreshed from outside the project")
	}
	out, _, _ := m.run("1.3.0", "setup", "--check")
	if !strings.Contains(out, inJSON("cd "+inCommand(t, m.path("work")))+" && cadenza setup --project --agent codex") {
		t.Fatalf("check must name the fix for the project: %s", out)
	}
	m.cwd = "work/src"
	m.write("work/src/x", "")
	if _, errOut, _ := m.run("1.3.0", "version"); !strings.Contains(errOut, "updated the installed agent guide") {
		t.Fatalf("inside the project: %q", errOut)
	}
	if m.read("work/.agents/skills/cadenza/SKILL.md") != guide.SkillFile("1.3.0") {
		t.Fatal("the project copy is refreshed from inside the project")
	}
}

func TestAGoneProjectIsNeverRecreated(t *testing.T) {
	m := newMachine(t)
	m.cwd = "work/app"
	m.write("work/app/x", "")
	m.mustRun("1.2.3", "setup", "--project", "--agent", "claude-code")
	m.cwd = "work"
	if err := os.RemoveAll(m.path("work/app")); err != nil {
		t.Fatal(err)
	}
	m.run("1.3.0", "version")
	m.mustRun("1.3.0", "setup", "--agent", "codex")
	if m.exists("work/app") {
		t.Fatal("a project folder that is gone was recreated")
	}
	out, _, _ := m.run("1.3.0", "setup", "--check")
	if strings.Contains(out, "project gone") {
		t.Fatalf("setup must forget projects that are gone: %s", out)
	}
}

func TestRefreshFailureIsReportedOnceAndOthersContinue(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs Unix permissions that bind")
	}
	m := newMachine(t)
	m.mustRun("1.2.3", "setup")
	locked := m.path("home/.claude/skills/cadenza")
	if err := os.Chmod(locked, 0o500); err != nil { //nolint:gosec // a folder, made read-only for the test
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(locked, 0o700); err != nil { //nolint:gosec // a folder, made writable again so TempDir can clean up
			t.Error(err)
		}
	})
	_, errOut, code := m.run("1.3.0", "version")
	if code != 0 {
		t.Fatal("a refresh failure must not fail the command")
	}
	if !strings.Contains(errOut, "could not update "+m.path(claudeSkill)+": permission denied; make it and its folder writable") {
		t.Fatalf("failure line: %q", errOut)
	}
	if m.read(agentsSkill) != guide.SkillFile("1.3.0") {
		t.Fatal("the other copies are still refreshed")
	}
	if _, errOut, _ = m.run("1.3.0", "version"); errOut != "" {
		t.Fatalf("the failure is reported once per upgrade, got %q", errOut)
	}
}

func TestUpgradeFromACLIWithoutRecordMovesBlocksToSkills(t *testing.T) {
	m := newMachine(t)
	m.write("config/cadenza.md", "old guide\n")
	m.write("home/.claude/CLAUDE.md", userClaude+oldBlock)
	m.write("home/.gemini/GEMINI.md", userGemini+oldBlock)
	if _, errOut, _ := m.run("1.3.0", "version"); !strings.Contains(errOut, "updated the installed agent guide") {
		t.Fatalf("no refresh: %q", errOut)
	}
	if m.read("home/.claude/CLAUDE.md") != userClaude || m.read(claudeSkill) != guide.SkillFile("1.3.0") {
		t.Fatal("the old Claude Code block must become a skill")
	}
	if m.read("home/.gemini/GEMINI.md") != userGemini || m.read(agentsSkill) != guide.SkillFile("1.3.0") {
		t.Fatal("the old Gemini block must become a skill")
	}
	if m.read("config/cadenza.md") != guide.File("1.3.0") {
		t.Fatal("the plain guide is refreshed")
	}
}

func TestSetupRemoveForgetsAndDeletesCopies(t *testing.T) {
	m := newMachine(t)
	m.mustRun("1.2.3", "setup")
	m.mustRun("1.2.3", "setup", "--remove", "--agent", "codex")
	if m.read(agentsSkill) != guide.SkillFile("1.2.3") {
		t.Fatal("the other agents still use the shared skill")
	}
	m.mustRun("1.2.3", "setup", "--remove", "--agent", "gemini")
	m.mustRun("1.2.3", "setup", "--remove", "--agent", "opencode")
	if m.read(agentsSkill) != guide.SkillFile("1.2.3") {
		t.Fatal("DeepSeek Harness still uses the shared skill")
	}
	out := m.mustRun("1.2.3", "setup", "--remove", "--agent", "dsh")
	if m.exists(agentsSkill) || m.exists("home/.agents/skills/cadenza") {
		t.Fatalf("the shared skill goes with its last user: %v", out)
	}
	m.mustRun("1.2.3", "setup", "--remove")
	if m.exists(claudeSkill) || m.exists("config/cadenza.md") {
		t.Fatal("removing the last agent removes every copy")
	}
	m.run("1.3.0", "version")
	if m.exists(claudeSkill) {
		t.Fatal("a removed copy never comes back by itself")
	}
	if out, _, code := m.run("1.3.0", "setup", "--check"); code != spec.ExitError || !strings.Contains(out, `"status":"missing"`) {
		t.Fatalf("check after removing everything: %s", out)
	}
}
