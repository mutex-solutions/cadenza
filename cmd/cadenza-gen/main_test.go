package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/guide"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

func TestArtifactLanguage(t *testing.T) {
	if !strings.Contains(CLIReference(), "--lang") || !strings.Contains(Guide(), "--lang") {
		t.Fatal("--lang belongs in both the CLI reference and the guide")
	}
}

// The pages example is JSON with links in it: outside a code block the docs
// would draw them.
func TestMCPReferenceShowsPagesAsCode(t *testing.T) {
	if !strings.Contains(MCPReference(), "```json\n"+template.LayoutExample+"\n```") {
		t.Error("the pages example is not in a code block")
	}
}

func TestTypeScriptCoversTheSpec(t *testing.T) {
	ts := TypeScript()
	for _, want := range []string{
		"export interface ShowInput {",
		"export interface SharedNoteInput {\n  base_version: number;\n  body: string;",
		"export interface ResponseFile extends FileRef {",
		"thread_id?: string;",
		"data?: unknown;",
		"headers: Record<string, string>;",
		`"library": { method: "GET", path: "/api/v1/library", auth: "owner"`,
		`"post": { input: ShowInput; output: ShowOutput };`,
		`"logout": { input: void; output: void };`,
		`"library": LibraryQuery;`,
		"export interface LibraryQuery {",
		`export const QuestionOpen = "open";`,
		"export const APIVersion = 1;",
	} {
		if !strings.Contains(ts, want) {
			t.Errorf("api.gen.ts lacks %q", want)
		}
	}
	// The web app loads the endpoint table before its first screen: descriptions stay in comments.
	_, table, _ := strings.Cut(ts, "export const endpoints = {")
	table, _, _ = strings.Cut(table, "} as const")
	if !strings.Contains(table, "/** Log out. */") || strings.Contains(table, "summary:") {
		t.Error("the endpoint table should carry each summary as a comment, not as data")
	}
}

// Every call is in one of the two tables, and in one only.
func TestTypeScriptTablesHoldEveryCallOnce(t *testing.T) {
	first, later := TypeScript(), LaterTypeScript()
	for _, name := range startCalls {
		if !slices.ContainsFunc(spec.Endpoints, func(e spec.Endpoint) bool { return e.Name == name }) {
			t.Errorf("startCalls names %q, which the spec does not define", name)
		}
	}
	for _, e := range spec.Endpoints {
		row := fmt.Sprintf("  %q: { method: %q, path: %q, auth: %q },\n", e.Name, e.Method, e.Path, e.Auth)
		if n := strings.Count(first, row) + strings.Count(later, row); n != 1 {
			t.Errorf("%s is in the tables %d times", e.Name, n)
		}
	}
}

// The guide, as generated and as committed, covers every agent command, flag
// and exit code in the spec, and stays within its size budget.
func TestGuideCoversTheSpec(t *testing.T) {
	if !strings.Contains(Guide(), "same `ask` keeps its id until you pick up the answer") {
		t.Error("missing the ask retry rule")
	}
	if !strings.Contains(Guide(), "Never ask for a password or key: `cadenza key --help`, if your server offers it") {
		t.Error("missing how an agent gets to use a password or key")
	}
	if !strings.Contains(Guide(), "`templates block`") {
		t.Error("missing the command for designing a block")
	}
	if !strings.Contains(Guide(), "Ask at the page or block") {
		t.Error("missing page or block advice")
	}
	for name, g := range map[string]string{"generated": Guide(), "committed": guide.Markdown} {
		for _, p := range coverageProblems(g, specContract()) {
			t.Errorf("%s guide: %s (add it to cmd/cadenza-gen/guide.go, then run make gen)", name, p)
		}
		// Agents load the guide into every session that uses Cadenza.
		if len(g) > guideBudget {
			t.Errorf("%s guide is %d bytes; keep it under %d", name, len(g), guideBudget)
		}
	}
	if !strings.Contains(Guide(), "self-contained HTML") {
		t.Error("the guide must say webpages are one self-contained HTML file")
	}
}

func TestCoverageCatchesAddedAndRemovedCommands(t *testing.T) {
	g := Guide()
	added := specContract()
	added.commands = append(append([]spec.Command(nil), added.commands...), spec.Command{Name: "pause", Agent: true,
		Flags: []spec.Flag{{Name: "to", Value: true}}, Exits: []spec.ExitCode{{Code: 3, Meaning: "not paused"}}})
	added.tools = append(append([]string(nil), added.tools...), "pause")
	want := []string{`command "pause" has no row in the guide`, "exit code 3 (not paused) is not in the guide",
		`MCP tool "pause" is not in the guide's "## MCP tools" section`}
	if got := coverageProblems(g, added); !reflect.DeepEqual(got, want) {
		t.Errorf("added command: got %q, want %q", got, want)
	}
	removed := specContract()
	removed.commands = nil
	for _, c := range spec.Commands {
		if c.Name != "reply" {
			removed.commands = append(removed.commands, c)
		}
	}
	got := strings.Join(coverageProblems(g, removed), "\n")
	if !strings.Contains(got, "the guide names `cadenza reply`, which the spec does not define") {
		t.Errorf("removed command not caught: %s", got)
	}
	// A flag must be in its own command's row, not just somewhere in the guide.
	moved := specContract()
	moved.commands = append([]spec.Command(nil), moved.commands...)
	for i, c := range moved.commands {
		if c.Name == "wait" {
			moved.commands[i].Flags = append(append([]spec.Flag(nil), c.Flags...), spec.Flag{Name: "no-ack"})
		}
	}
	want = []string{"flag --no-ack is not in the guide's row for wait"}
	if got := coverageProblems(g, moved); !reflect.DeepEqual(got, want) {
		t.Errorf("flag in another command's row: got %q, want %q", got, want)
	}
	if p := coverageProblems("cadenza post --gone", contract{}); len(p) != 2 {
		t.Errorf("unknown command and flag: %q", p)
	}
}

func TestSkillHasFrontmatterAndTheGuide(t *testing.T) {
	s := Skill()
	if !strings.HasPrefix(s, "---\nname: cadenza\ndescription: ") || !strings.HasSuffix(s, "\n---\n"+Guide()) {
		t.Fatalf("SKILL.md:\n%.300s", s)
	}
	// Skill loaders cap descriptions at 1024 characters.
	if len(skillDescription) > 1024 || strings.ContainsAny(skillDescription, "<>:\n") {
		t.Error("the skill description must be one plain line under 1024 characters")
	}
}

// The committed generated files must match the generator (CI runs make gen too).
func TestGeneratedFilesAreUpToDate(t *testing.T) {
	root := filepath.Join("..", "..")
	for path, want := range generated() {
		got, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatalf("%s: %v (run make gen)", path, err)
		}
		if string(got) != want {
			t.Errorf("%s is stale; run make gen", path)
		}
	}
}

// The guide must not promise more than the CLI does: it hides secrets in
// text and pages, and only warns about those in other files.
func TestGuideSaysWhichSecretsAreOnlyWarnedAbout(t *testing.T) {
	if !strings.Contains(Guide(), "in other files only warned about") {
		t.Fatal("the guide doesn't say that secrets in other files are only warned about")
	}
}
