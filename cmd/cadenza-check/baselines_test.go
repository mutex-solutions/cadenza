package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitT runs git in the current directory and fails the test on error.
func gitT(t *testing.T, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)
	if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func write(t *testing.T, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func checkBaselines() (int, string) {
	var out bytes.Buffer
	code := run([]string{"baselines", "-against", "main"}, &out, &out)
	return code, out.String()
}

func TestBaselinesMayOnlyShrink(t *testing.T) {
	repo(t, map[string]string{
		"scripts/size-baseline.txt": "file-lines a.go 600\n",
		"web/.prettierignore":       "**/dist\napps/old.ts\n",
	})
	gitT(t, "add", "-A")
	gitT(t, "commit", "-q", "-m", "base")
	gitT(t, "branch", "-M", "main")
	gitT(t, "switch", "-q", "-c", "work")
	if code, out := checkBaselines(); code != 0 {
		t.Fatalf("unchanged: %d %s", code, out)
	}

	// Lowering and removing are fine; .golangci.yml didn't exist at the base.
	write(t, "scripts/size-baseline.txt", "file-lines a.go 550\n")
	write(t, "web/.prettierignore", "**/dist\n")
	write(t, ".golangci.yml", "x: 1\n")
	if code, out := checkBaselines(); code != 0 {
		t.Fatalf("shrinking: %d %s", code, out)
	}

	write(t, "scripts/size-baseline.txt", "file-lines a.go 601\nfunc-lines b.go F 90\n")
	write(t, "web/.prettierignore", "**/dist\napps/new.ts\n")
	code, out := checkBaselines()
	for _, want := range []string{
		"scripts/size-baseline.txt: raised from 600 to 601: file-lines a.go",
		"scripts/size-baseline.txt: added: func-lines b.go F",
		"web/.prettierignore: added: apps/new.ts",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
	if code != 1 {
		t.Fatalf("growing: code %d", code)
	}
}

func TestBaselinesNeedsTheBranch(t *testing.T) {
	repo(t, nil)
	if code, out := checkBaselines(); code != 1 || !strings.Contains(out, "fetch-depth: 0") {
		t.Fatalf("no main branch: %d %s", code, out)
	}
}
