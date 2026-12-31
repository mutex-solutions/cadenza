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
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
		// Generated pages are checked too: their examples must run.
		if rel == "reference/agent-guide.md" || slices.ContainsFunc(skip, func(p string) bool { return strings.HasPrefix(rel, p) }) {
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

// Closing a link and removing a person are different operations, even after a restore.
func TestDocsDistinguishShareFromCopies(t *testing.T) {
	for file, terms := range map[string][]string{
		"internal/kernel/words.md":           {"| **share** |", "same artifact", "| **share link** |", "| **trace** |"},
		"docs/reference/server-commands.md":  {"`open-links` checks share links", "Who can see it", "Keep up to date", "`people_removed`", "`missing_shares`", "accept again", "who left"},
		"docs/maintainers/hosted-runbook.md": {"`open-links` checks share links", "Who can see it", "`people_removed`", "`missing_shares`", "accept again", "who left"},
	} {
		text, err := os.ReadFile(filepath.Join("..", "..", file))
		if err != nil {
			t.Fatal(err)
		}
		for _, term := range terms {
			if !strings.Contains(string(text), term) {
				t.Errorf("%s lacks %q", file, term)
			}
		}
	}
}

func TestDocProblemsCatchesUnknownNames(t *testing.T) {
	got := docProblems("Run `cadenza post --title T --gone` then `cadenza vanish`, with CADENZA_NOPE=1 and CADENZA_MODE.\n" +
		"```sh\ncadenza wait q_123 --timeout 5m | jq .\ncadenza post --template plan --data @plan.json\n```\n" +
		"```json\n{\"text\": \"`cadenza show --file` is gone\"}\n```\n" +
		"Agents run `cadenza post`.\n")
	want := []string{
		"cadenza post has no flag --gone",
		"cadenza vanish is not a command",
		"cadenza post --template plan --data @plan.json has no --title, which post needs",
		"CADENZA_NOPE is not a variable the server or the CLI reads",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Directions to a page of the server's admin area, in the docs and in the server's messages, use the name its menu has.
func TestServerAdminPagesAreCalledWhatTheMenuCallsThem(t *testing.T) {
	root := filepath.Join("..", "..")
	menu, err := os.ReadFile(filepath.Join(root, "client", "packages", "app-state", "src", "accounts", "admin.ts"))
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, m := range adminLabel.FindAllStringSubmatch(string(menu), -1) {
		labels = append(labels, m[1])
	}
	seen := 0
	for _, dir := range []string{"docs", "cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			ext := filepath.Ext(path)
			if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") || (ext != ".md" && ext != ".go") {
				return err
			}
			text, err := os.ReadFile(path) //nolint:gosec // the repository's own files
			n, problems := adminDirections(string(text), labels)
			seen += n
			for _, p := range problems {
				t.Errorf("%s: %s", path, p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(labels) == 0 || seen == 0 {
		t.Fatalf("nothing checked: %d menu names, %d directions", len(labels), seen)
	}
}

// adminDirections counts the directions to a server admin page in text, and lists the wrong ones.
func adminDirections(text string, labels []string) (seen int, problems []string) {
	for _, m := range settingsPath.FindAllStringSubmatch(strings.Join(strings.Fields(text), " "), -1) {
		switch m[1] {
		case "Sign-in":
			problems = append(problems, "Settings has no page Sign-in; the server's is Settings → Server admin → Sign-up and sign-in")
		case "Server admin":
			seen++
			if !slices.Contains(labels, m[2]) {
				problems = append(problems, fmt.Sprintf("Server admin has no page %q; it has %q", m[2], labels))
			}
		}
	}
	return seen, problems
}

var (
	adminLabel = regexp.MustCompile(`key: "[a-z]+", label: "([^"]+)"`)
	// "Settings → Devices", "Settings → Server admin → Server".
	settingsPath = regexp.MustCompile(`Settings → ([A-Za-z][A-Za-z -]*[a-z])(?: → ([A-Za-z][A-Za-z -]*[a-z]))?`)
)

var (
	// A command is `cadenza` at the start of a code line or of inline code,
	// not an image name (ghcr.io/…/cadenza) or prose ("this cadenza is 0.1.7").
	docCommand  = regexp.MustCompile("(?m)(?:^[ \t]*|`)cadenza ([a-z][a-z-]*)([^`|;&\n]*)")
	docFlag     = regexp.MustCompile(`(?:^|\s)--([a-z][a-z-]*)`)
	docVariable = regexp.MustCompile(`\bCADENZA_[A-Z0-9_]*[A-Z0-9]\b`)
	jsonBlock   = regexp.MustCompile("(?ms)^```json\n.*?^```")
	// Read by the install scripts, not by the server or the CLI.
	installerVars = []string{"CADENZA_VERSION", "CADENZA_INSTALL_DIR", "CADENZA_SKIP_CHECKSUM", "CADENZA_SKIP_SIGNATURE", "CADENZA_COMPOSE_DIR", "CADENZA_TRUST_FOLDER"}
)

// docProblems lists the commands, flags and variables a page names that the
// code does not have.
func docProblems(text string) []string {
	var problems []string
	// JSON examples are data (a template's example may quote an old command), not commands to run.
	commands := jsonBlock.ReplaceAllString(text, "")
	for _, m := range docCommand.FindAllStringSubmatch(commands, -1) {
		problems = append(problems, commandUseProblems(m[1], m[2])...)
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

// commandUseProblems checks one `cadenza <name> <args>` a page shows.
func commandUseProblems(name, args string) []string {
	cmd, ok := spec.LookupCommand(name)
	if !ok {
		// "help", the server's log line "cadenza server listening", and
		// "key", a command only where the server has it on.
		if name == "help" || name == "server" || name == "key" {
			return nil
		}
		return []string{fmt.Sprintf("cadenza %s is not a command", name)}
	}
	var problems []string
	// A post example with arguments must give its title, or it fails when run.
	if cmd.Name == "post" && strings.Contains(args, "--") && !strings.Contains(args, "--title") {
		problems = append(problems, fmt.Sprintf("cadenza post%s has no --title, which post needs", strings.TrimRight(args, " ")))
	}
	for _, f := range docFlag.FindAllStringSubmatch(args, -1) {
		known := slices.ContainsFunc(cmd.Flags, func(x spec.Flag) bool { return x.Name == f[1] }) ||
			slices.ContainsFunc(spec.GlobalFlags, func(x spec.Flag) bool { return x.Name == f[1] }) || f[1] == "help"
		if !known {
			problems = append(problems, fmt.Sprintf("cadenza %s has no flag --%s", cmd.Name, f[1]))
		}
	}
	return problems
}
