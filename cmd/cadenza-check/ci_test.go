package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

// cmd runs one command and returns its exit code, output and error output.
func cmd(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestChangesBetweenCommits(t *testing.T) {
	repo(t, map[string]string{"CONTRIBUTING.md": "hi\n", "internal/a.go": "package a\n"})
	gitT(t, "add", ".")
	gitT(t, "commit", "-q", "-m", "base")
	gitT(t, "tag", "base")

	write(t, "CONTRIBUTING.md", "hello\n")
	gitT(t, "commit", "-q", "-am", "prose")
	code, out, log := cmd("changes", "-base", "base")
	if code != 0 || out != "go=false\nweb=false\nui=false\nandroid=false\ne2e=false\nmacos=false\ndocs=false\n" || log != "" {
		t.Fatalf("prose only: code %d, out %q, log %q", code, out, log)
	}

	write(t, "client/packages/core/x.ts", "export {}\n")
	gitT(t, "add", ".")
	gitT(t, "commit", "-q", "-m", "web")
	code, out, log = cmd("changes", "-base", "base")
	if code != 0 || out != "go=false\nweb=true\nui=true\nandroid=true\ne2e=true\nmacos=false\ndocs=false\n" {
		t.Fatalf("web: code %d, out %q", code, out)
	}
	if !strings.Contains(log, "android: client/packages/core/x.ts") {
		t.Fatalf("log does not say why: %q", log)
	}

	// A name with a space and a non-ASCII letter arrives whole, unquoted.
	write(t, "client/apps/web/src/Größe tab.tsx", "export {}\n")
	gitT(t, "add", ".")
	gitT(t, "commit", "-q", "-m", "odd name")
	code, out, log = cmd("changes", "-base", "HEAD^")
	if code != 0 || out != "go=false\nweb=true\nui=true\nandroid=false\ne2e=false\nmacos=false\ndocs=false\n" || !strings.Contains(log, "web: client/apps/web/src/Größe tab.tsx") {
		t.Fatalf("odd name: code %d, out %q, log %q", code, out, log)
	}
}

func TestChangesAllAndErrors(t *testing.T) {
	if code, out, _ := cmd("changes", "-all"); code != 0 || out != "go=true\nweb=true\nui=true\nandroid=true\ne2e=true\nmacos=true\ndocs=true\n" {
		t.Fatalf("-all: code %d, out %q", code, out)
	}
	if code, _, errOut := cmd("changes"); code != 1 || !strings.Contains(errOut, "-base") {
		t.Fatalf("no base: code %d, %q", code, errOut)
	}
	repo(t, nil)
	if code, _, errOut := cmd("changes", "-base", "nope"); code != 1 || !strings.Contains(errOut, "diff --name-only") {
		t.Fatalf("bad base: code %d, %q", code, errOut)
	}
}

func TestShard(t *testing.T) {
	repo(t, map[string]string{
		"w.txt":    "# weights\nex/slow 100\n",
		"pkgs.txt": "ex/a\nex/slow\nex/b\n",
	})
	code, out, errOut := cmd("shard", "-total", "2", "-index", "1", "-weights", "w.txt", "-packages", "pkgs.txt")
	if code != 0 || out != "ex/slow\n" {
		t.Fatalf("shard 1: code %d, out %q, %s", code, out, errOut)
	}
	if code, out, _ = cmd("shard", "-total", "2", "-index", "2", "-weights", "w.txt", "-packages", "pkgs.txt"); out != "ex/a\nex/b\n" {
		t.Fatalf("shard 2: code %d, out %q", code, out)
	}
	for _, args := range [][]string{
		{"-total", "2", "-index", "3", "-weights", "w.txt", "-packages", "pkgs.txt"},
		{"-weights", "missing.txt", "-packages", "pkgs.txt"},
		{"-weights", "pkgs.txt", "-packages", "pkgs.txt"},
	} {
		if code, _, _ := cmd(append([]string{"shard"}, args...)...); code != 1 {
			t.Errorf("shard %v: code %d, want 1", args, code)
		}
	}
}

func TestQuarantine(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	repo(t, map[string]string{
		"none.txt": "# nothing flaky\n",
		"some.txt": "TestB " + today + " https://github.com/o/r/issues/2\nTestA " + today + " https://github.com/o/r/issues/1\n",
		"old.txt":  "TestOld 2020-01-01 https://github.com/o/r/issues/3\n",
		"bad.txt":  "TestA\n",
	})
	if code, out, _ := cmd("quarantine", "-list", "none.txt"); code != 0 || out != "\n" {
		t.Fatalf("empty list: code %d, out %q", code, out)
	}
	if code, out, _ := cmd("quarantine", "-list", "some.txt"); code != 0 || out != "^(TestA|TestB)$\n" {
		t.Fatalf("list: code %d, out %q", code, out)
	}
	if code, out, _ := cmd("quarantine", "-list", "some.txt", "-issues"); code != 0 || out != "https://github.com/o/r/issues/2\nhttps://github.com/o/r/issues/1\n" {
		t.Fatalf("issues: code %d, out %q", code, out)
	}
	if code, out, _ := cmd("quarantine", "-list", "some.txt", "-expired"); code != 0 || out != "" {
		t.Fatalf("fresh entries: code %d, out %q", code, out)
	}
	if code, out, _ := cmd("quarantine", "-list", "old.txt", "-expired"); code != 1 || !strings.Contains(out, "FAIL TestOld has been quarantined since 2020-01-01") {
		t.Fatalf("old entry: code %d, out %q", code, out)
	}
	if code, _, errOut := cmd("quarantine", "-list", "bad.txt"); code != 1 || !strings.Contains(errOut, "bad.txt: line 1") {
		t.Fatalf("no issue: code %d, %q", code, errOut)
	}
}

func TestCITime(t *testing.T) {
	slow := `{"workflow_runs": [
	 {"id": 1, "head_branch": "a", "conclusion": "success", "run_started_at": "2026-12-14T10:00:00Z", "updated_at": "2026-12-14T10:15:00Z"}]}`
	repo(t, map[string]string{"slow.json": slow})

	code, out, _ := cmd("ci-time", "-runs", "slow.json", "-summary", "summary.md")
	if code != 0 || !strings.Contains(out, "::warning::CI takes 15m0s") {
		t.Fatalf("over budget: code %d, out %q", code, out)
	}
	summary, err := os.ReadFile("summary.md")
	if err != nil || !strings.Contains(string(summary), "median **15m0s**") {
		t.Fatalf("summary: %v %q", err, summary)
	}

	code, out, _ = cmd("ci-time", "-runs", "slow.json", "-budget", "20m")
	if code != 0 || strings.Contains(out, "::warning::") || !strings.Contains(out, "### CI time") {
		t.Fatalf("within budget: code %d, out %q", code, out)
	}
	if code, _, _ := cmd("ci-time", "-runs", "missing.json"); code != 1 {
		t.Fatalf("missing file: code %d", code)
	}
}
