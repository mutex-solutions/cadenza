package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The hand-written docs name only commands, flags and variables the code
// has: a renamed flag or a removed variable fails here, not in a reader's
// terminal. Maintainer notes, the hosted runbook, release notes (history)
// and the generated pages are left out.
func TestDocsNameOnlyWhatTheCodeHas(t *testing.T) {
	root := filepath.Join("..", "..", "docs")
	skip := []string{"maintainers/", "hosted/", "release-notes/", "cadenza.md"}
	generatedDocs := referencePages()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
		if _, gen := generatedDocs["docs/"+rel]; gen || rel == "reference/agent-guide.md" ||
			slices.ContainsFunc(skip, func(p string) bool { return strings.HasPrefix(rel, p) }) {
			return nil
		}
		text, err := os.ReadFile(path) //nolint:gosec // the repository's own docs
		if err != nil {
			return err
		}
		for _, p := range docProblems(string(text)) {
			t.Errorf("docs/%s: %s", rel, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDocProblemsCatchesUnknownNames(t *testing.T) {
	got := docProblems("Run `cadenza post --title T --gone` then `cadenza vanish`, with CADENZA_NOPE=1 and CADENZA_MODE.\n" +
		"```sh\ncadenza wait q_123 --timeout 5m | jq .\n```\n")
	want := []string{
		"cadenza post has no flag --gone",
		"cadenza vanish is not a command",
		"CADENZA_NOPE is not a variable the server or the CLI reads",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

var (
	// A command is `cadenza` at the start of a code line or of inline code,
	// not an image name (ghcr.io/…/cadenza) or prose ("this cadenza is 0.1.7").
	docCommand  = regexp.MustCompile("(?m)(?:^[ \t]*|`)cadenza ([a-z][a-z-]*)([^`|;&\n]*)")
	docFlag     = regexp.MustCompile(`(?:^|\s)--([a-z][a-z-]*)`)
	docVariable = regexp.MustCompile(`\bCADENZA_[A-Z0-9_]*[A-Z0-9]\b`)
	// Read by install.sh, not by the server or the CLI.
	installerVars = []string{"CADENZA_VERSION", "CADENZA_INSTALL_DIR", "CADENZA_SKIP_CHECKSUM"}
)

// docProblems lists the commands, flags and variables a page names that the
// code does not have.
func docProblems(text string) []string {
	var problems []string
	for _, m := range docCommand.FindAllStringSubmatch(text, -1) {
		cmd, ok := spec.LookupCommand(m[1])
		if !ok {
			// "help", and the server's log line "cadenza server listening".
			if m[1] != "help" && m[1] != "server" {
				problems = append(problems, fmt.Sprintf("cadenza %s is not a command", m[1]))
			}
			continue
		}
		for _, f := range docFlag.FindAllStringSubmatch(m[2], -1) {
			known := slices.ContainsFunc(cmd.Flags, func(x spec.Flag) bool { return x.Name == f[1] }) ||
				slices.ContainsFunc(spec.GlobalFlags, func(x spec.Flag) bool { return x.Name == f[1] }) || f[1] == "help"
			if !known {
				problems = append(problems, fmt.Sprintf("cadenza %s has no flag --%s", cmd.Name, f[1]))
			}
		}
	}
	for _, v := range docVariable.FindAllString(text, -1) {
		known := slices.ContainsFunc(app.EnvVars, func(x app.EnvVar) bool { return x.Name == v }) ||
			slices.ContainsFunc(spec.CLIEnv, func(x spec.EnvVar) bool { return x.Name == v }) || slices.Contains(installerVars, v)
		if !known && !slices.Contains(problems, v+" is not a variable the server or the CLI reads") {
			problems = append(problems, v+" is not a variable the server or the CLI reads")
		}
	}
	return problems
}
