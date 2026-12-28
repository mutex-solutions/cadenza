package app

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Both places that download Maestro know the same file.
func TestMaestroIsCheckedBeforeItRuns(t *testing.T) {
	script, err := os.ReadFile("../../scripts/ios-e2e.sh")
	if err != nil {
		t.Fatal(err)
	}
	version := regexp.MustCompile(`(?m)^maestro_version=(.+)$`).FindSubmatch(script)
	sum := regexp.MustCompile(`(?m)^maestro_sha256=([0-9a-f]{64})$`).FindSubmatch(script)
	if version == nil || sum == nil {
		t.Fatal("scripts/ios-e2e.sh pins no Maestro")
	}
	requireAll(t, "android-e2e.yml", workflowJobs(t, "android-e2e.yml")["maestro"],
		"MAESTRO_VERSION: "+string(version[1])+"\n", "MAESTRO_SHA256: "+string(sum[1])+"\n")
	fakes := map[string]string{
		"curl":  `while [ "$1" != -o ]; do shift; done; echo changed > "$2"`,
		"unzip": `echo unzip >> "$CALLS"`,
	}
	dir := t.TempDir()
	calls, err := runStep(t, "android-e2e.yml", "maestro", "Install Maestro", fakes, "RUNNER_TEMP="+dir, "HOME="+dir,
		"GITHUB_PATH="+filepath.Join(dir, "path"), "MAESTRO_VERSION="+string(version[1]), "MAESTRO_SHA256="+string(sum[1]))
	if err == nil || calls != "" {
		t.Errorf("another file was unpacked: %v, %q", err, calls)
	}
}

// The checks that download sqlc and gitleaks compare the file with its
// checksum before they unpack it, and unpack it as the runner's own user.
func TestDownloadedToolsAreCheckedBeforeTheyAreUnpacked(t *testing.T) {
	fakes := map[string]string{
		"curl": `out=; while [ $# -gt 0 ]; do [ "$1" != -o ] || out=$2; shift; done; if [ -n "$out" ]; then echo changed > "$out"; else echo changed; fi`,
		"tar":  `echo "tar $*" >> "$CALLS"`,
		"sudo": `echo "sudo $*" >> "$CALLS"`,
	}
	downloaded := fmt.Sprintf("%x", sha256.Sum256([]byte("changed\n")))
	for _, c := range []struct{ workflow, job, step, tool, name string }{
		{"ci.yml", "lint-go", "Install sqlc", "SQLC", "sqlc"},
		{"gitleaks.yml", "scan", "Install gitleaks", "GITLEAKS", "gitleaks"},
	} {
		job := workflowJobs(t, c.workflow)[c.job]
		pin := regexp.MustCompile(c.tool + `_VERSION: (\S+)\n +` + c.tool + `_SHA256: [0-9a-f]{64}\n`).FindStringSubmatch(job)
		if pin == nil {
			t.Errorf("%s: %q names no version with the checksum of its download", c.workflow, c.step)
			pin = []string{"", "1"}
		}
		for sum, unpacked := range map[string]bool{strings.Repeat("0", 64): false, downloaded: true} {
			dir := t.TempDir()
			calls, err := runStep(t, c.workflow, c.job, c.step, fakes, "RUNNER_TEMP="+dir, "GITHUB_PATH="+filepath.Join(dir, "path"),
				c.tool+"_VERSION="+pin[1], c.tool+"_SHA256="+sum)
			want := ""
			if unpacked {
				want = fmt.Sprintf("tar -xzf %[1]s/%[2]s.tar.gz -C %[1]s/%[2]s %[2]s\n", dir, c.name)
			}
			path, _ := os.ReadFile(filepath.Join(dir, "path"))
			if (err == nil) != unpacked || calls != want || (string(path) == filepath.Join(dir, c.name)+"\n") != unpacked {
				t.Errorf("%s with the checksum %s: %v, unpacked with %q, on the path %q", c.name, sum[:8], err, calls, path)
			}
		}
	}
}
