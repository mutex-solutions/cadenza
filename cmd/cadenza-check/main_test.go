package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	for _, args := range [][]string{nil, {"bogus"}} {
		if code := run(args, &out, &errOut); code != 2 {
			t.Errorf("run(%v) = %d, want 2", args, code)
		}
	}
	if !strings.Contains(errOut.String(), "usage:") {
		t.Errorf("want usage, got %q", errOut.String())
	}
}

// repo makes a git repository in a temporary directory and moves into it.
func repo(t *testing.T, files map[string]string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func size(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := run(append([]string{"size"}, args...), &out, &out)
	return code, out.String()
}

func TestSizeSeedCheckAndShrink(t *testing.T) {
	big := "package p\n" + strings.Repeat("// x\n", 520)
	repo(t, map[string]string{"p/big.go": big, "p/ok.go": "package p\n"})

	if code, out := size(t, "-baseline", "base.txt"); code != 1 || !strings.Contains(out, "open base.txt") {
		t.Fatalf("no baseline: code %d, %s", code, out)
	}
	if code, out := size(t, "-baseline", "base.txt", "-seed"); code != 0 {
		t.Fatalf("seed: code %d, %s", code, out)
	}
	if code, out := size(t, "-baseline", "base.txt", "-seed"); code != 1 || !strings.Contains(out, "may only shrink") {
		t.Fatalf("second seed must refuse: code %d, %s", code, out)
	}
	if code, out := size(t, "-baseline", "base.txt"); code != 0 {
		t.Fatalf("check after seed: code %d, %s", code, out)
	}

	if err := os.WriteFile("p/big.go", []byte(big+"// more\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := size(t, "-baseline", "base.txt"); code != 1 || !strings.Contains(out, "grew from 521 to 522") {
		t.Fatalf("growth must fail: code %d, %s", code, out)
	}

	if err := os.WriteFile("p/big.go", []byte("package p\n"+strings.Repeat("// x\n", 510)), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := size(t, "-baseline", "base.txt"); code != 1 || !strings.Contains(out, "STALE") {
		t.Fatalf("a shrunk file must ask for a lower baseline: code %d, %s", code, out)
	}
	if code, out := size(t, "-baseline", "base.txt", "-update"); code != 0 {
		t.Fatalf("update: code %d, %s", code, out)
	}
	if b, _ := os.ReadFile("base.txt"); !strings.Contains(string(b), "file-lines p/big.go 511") {
		t.Fatalf("baseline not lowered: %s", b)
	}
}

func TestLicensesNeedsAPolicy(t *testing.T) {
	repo(t, nil)
	var out bytes.Buffer
	if code := run([]string{"licenses", "-policy", "missing.txt"}, &out, &out); code != 1 {
		t.Fatalf("code %d, %s", code, out.String())
	}
}

func TestNames(t *testing.T) {
	const folder = "client/apps/mobile/src/"
	repo(t, map[string]string{folder + "Steps.tsx": "", folder + "steps.ts": ""})
	var out bytes.Buffer
	want := folder + "steps.ts: clashes with " + folder + "Steps.tsx when imported without extensions"
	if code := run([]string{"names"}, &out, &out); code != 1 || !strings.Contains(out.String(), want) {
		t.Fatalf("two names that differ by capitals: code %d, %s", code, out.String())
	}
	if err := os.Rename(folder+"steps.ts", folder+"trail.ts"); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"names"}, &out, &out); code != 0 {
		t.Fatalf("after the rename: code %d, %s", code, out.String())
	}
}
