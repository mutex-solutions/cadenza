package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Every CADENZA_* variable the CLI reads is in spec.CLIEnv, which the
// configuration reference is generated from, and the list has nothing else.
func TestEveryVariableTheCLIReadsIsListed(t *testing.T) {
	literal := regexp.MustCompile(`"(CADENZA_[A-Z0-9_]+)"`)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(string(src), "//go:build keyhelpertrial\n") {
			continue // in no program that is shipped
		}
		for _, m := range literal.FindAllStringSubmatch(string(src), -1) {
			seen[m[1]] = true
			if !slices.ContainsFunc(spec.CLIEnv, func(v spec.EnvVar) bool { return v.Name == m[1] }) {
				t.Errorf("%s reads %s, which is not in spec.CLIEnv", f, m[1])
			}
		}
	}
	for _, v := range spec.CLIEnv {
		if !seen[v.Name] {
			t.Errorf("spec.CLIEnv lists %s, which the CLI never reads", v.Name)
		}
	}
}
