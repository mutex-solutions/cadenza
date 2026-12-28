package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// actionPins runs scripts/check-action-pins.sh on a repository with these
// steps in a workflow; none means this repository.
func actionPins(t *testing.T, steps string) (string, error) {
	t.Helper()
	root := "../.."
	if steps != "" {
		body, err := os.ReadFile("../../scripts/check-action-pins.sh")
		if err != nil {
			t.Fatal(err)
		}
		root = t.TempDir()
		for name, text := range map[string]string{
			"scripts/check-action-pins.sh":    string(body),
			".github/workflows/ci.yml":        "jobs:\n  a:\n    steps:\n" + steps,
			".github/actions/x/action.yml":    "runs:\n  steps:\n    - uses: actions/cache@" + strings.Repeat("a", 40) + " # v6\n",
			".github/actions/x/README.md.txt": "",
		} {
			file := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	out, err := exec.Command("sh", filepath.Join(root, "scripts/check-action-pins.sh")).CombinedOutput() //nolint:gosec // a script of this repository
	return string(out), err
}

func TestEveryActionIsPinned(t *testing.T) {
	if out, err := actionPins(t, ""); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	commit, digest := strings.Repeat("0a", 20), strings.Repeat("0a", 32)
	for step, ok := range map[string]bool{
		"- uses: a/b@" + commit + " # v1":            true,
		`- uses: "a/b/c@` + commit + `"`:             true,
		"- uses: ./.github/actions/setup-go":         true,
		"- uses: docker://alpine@sha256:" + digest:   true,
		"# it uses: a/b":                             true,
		"- uses: a/b@v1":                             false,
		"- uses: a/b@" + commit[:39]:                 false,
		"- uses: a/b":                                false,
		"- {name: x, uses: a/b@main}":                false,
		"- uses: 'a/b@v1'":                           false,
		"- uses: docker://alpine:3":                  false,
		"- uses: docker://alpine":                    false,
		"- uses: docker://alpine@" + commit:          false,
		"- uses: docker://alpine@sha256:" + "0a0a":   false,
		"- name: x\n        uses: docker://a/b:next": false,
		"- uses:\n          a/b@v1":                  false,
		"- uses : a/b@v1":                            false,
		`- "uses" : a/b@v1`:                          false,
		`- {"uses":"a/b@v1"}`:                        false,
		"- uses : a/b@" + commit:                     true,
		"- ? uses\n        : a/b@v1":                 false,
		"- ? 'uses' # x\n        : a/b@v1":           false,
		"- ?\n          uses\n        : a/b@v1":      false,
		"- {name: x, ? uses : a/b@v1}":               false,
		"- name: what it uses":                       true,
		"- ? !!str uses\n        : a/b@v1":           false,
		"- ?\n          &k uses\n        : a/b@v1":   false,
		`- "us\x65s": a/b@v1`:                        false,
		`- {name: x, "\u0075ses" : a/b@v1}`:          false,
		"- ? \"us\\x65s\"\n        : a/b@v1":         false,
		"- ?\n         \"\\x75ses\"\n       : x@v1":  false,
		`- run: test "$a" = "b\c" && echo "d: e"`:    true,
	} {
		if out, err := actionPins(t, "      "+step+"\n"); (err == nil) != ok {
			t.Errorf("%s: %v, want ok %t\n%s", step, err, ok, out)
		}
	}
}
