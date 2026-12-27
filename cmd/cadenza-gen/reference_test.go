package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// Every reference page starts with the frontmatter the docs site reads and
// says it is generated.
func TestReferencePagesHaveFrontmatter(t *testing.T) {
	pages := referencePages()
	pages["docs/reference/agent-guide.md"] = AgentGuideReference()
	for path, body := range pages {
		if !strings.HasPrefix(body, "---\ntitle: ") || !strings.Contains(body, "\ndescription: ") ||
			!strings.Contains(body, "\n---\n\n"+referenceNote+"\n") {
			t.Errorf("%s lacks its frontmatter or generated note:\n%.200s", path, body)
		}
	}
}

// The reference pages cover the whole contract: a command, tool, call,
// template, error kind or variable added to the code shows up, or the test
// says what is missing.
func TestReferenceCoversTheCode(t *testing.T) {
	want := map[string][]string{}
	cli := CLIReference()
	for _, c := range spec.Commands {
		want["cli"] = append(want["cli"], "### "+c.Name+"\n")
		for _, f := range c.CurrentFlags() {
			if !strings.Contains(commandSection(c), "`--"+f.Name+"`") {
				t.Errorf("cli.md: %s lacks --%s", c.Name, f.Name)
			}
		}
	}
	for _, n := range mcptools.ToolNames(true) {
		want["mcp"] = append(want["mcp"], "## "+n+"\n")
	}
	for _, e := range spec.Endpoints {
		want["api"] = append(want["api"], "`"+e.Method+" "+e.Path+"`")
	}
	for _, d := range template.Builtins() {
		want["templates"] = append(want["templates"], "### "+d.Name+"\n")
	}
	for _, b := range template.Blocks() {
		want["templates"] = append(want["templates"], "| `"+string(b)+"` |")
	}
	for _, k := range kernel.Kinds {
		want["errors"] = append(want["errors"], "| `"+string(k)+"` |")
	}
	for _, v := range app.EnvVars {
		want["configuration"] = append(want["configuration"], "| `"+v.Name+"` |")
	}
	for _, v := range spec.CLIEnv {
		want["configuration"] = append(want["configuration"], "| `"+v.Name+"` |")
	}
	pages := map[string]string{"cli": cli, "mcp": MCPReference(), "api": APIReference(), "templates": TemplatesReference(),
		"errors": ErrorsReference(), "configuration": ConfigurationReference()}
	for page, needles := range want {
		for _, n := range needles {
			if !strings.Contains(pages[page], n) {
				t.Errorf("%s reference lacks %q", page, strings.TrimSpace(n))
			}
		}
	}
}

func TestReferenceDescribesCLIOutput(t *testing.T) {
	cli := CLIReference()
	paths := regexp.MustCompile(`[/\w-]+`).FindAllString(cli, -1)
	if !slices.Contains(paths, "/api/mcp") || slices.Contains(paths, "/mcp") {
		t.Error("CLI reference must name /api/mcp and omit the obsolete /mcp address")
	}
	for _, page := range []struct {
		name, body, oldDefault string
	}{
		{"CLI reference", cli, "Every command prints short JSON"},
		{"agent guide", Guide(), "All commands print short JSON"},
		{"errors reference", ErrorsReference(), ""},
	} {
		t.Run(page.name, func(t *testing.T) {
			for _, want := range []string{"--json", "CADENZA_OUTPUT=json"} {
				if !strings.Contains(page.body, want) {
					t.Errorf("does not document %s", want)
				}
			}
			if page.oldDefault != "" && strings.Contains(page.body, page.oldDefault) {
				t.Error("still claims JSON is the default")
			}
		})
	}
}

func TestBucketSettingWarnsAgainstSharing(t *testing.T) {
	for line := range strings.SplitSeq(ConfigurationReference(), "\n") {
		if strings.HasPrefix(line, "| `CADENZA_S3_BUCKET` |") &&
			strings.Contains(line, "separate bucket") && strings.Contains(line, "delete") {
			return
		}
	}
	t.Error("CADENZA_S3_BUCKET must warn that sharing a bucket can delete another server's files")
}

func TestConfigurationHeadingsAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for line := range strings.SplitSeq(ConfigurationReference(), "\n") {
		if strings.HasPrefix(line, "## ") {
			if seen[line] {
				t.Errorf("repeated configuration heading: %s", line)
			}
			seen[line] = true
		}
	}
}

func TestEveryKindHasAMeaningAndEveryAuthASection(t *testing.T) {
	for _, k := range kernel.Kinds {
		if kindMeanings[k] == "" {
			t.Errorf("error kind %s has no meaning in kindMeanings", k)
		}
	}
	for _, e := range spec.Endpoints {
		found := false
		for _, s := range apiSections {
			found = found || s.auth == e.Auth
		}
		if !found {
			t.Errorf("endpoint %s: auth %q has no section in apiSections", e.Name, e.Auth)
		}
	}
}

func TestTableCellsStayOnOneRow(t *testing.T) {
	if got := cell("a | b\nc"); got != `a \| b c` {
		t.Errorf("cell = %q", got)
	}
	if got := code("a`b"); got != "`` a`b ``" {
		t.Errorf("code = %q", got)
	}
	if got := yamlScalar("The guide: commands"); got != `"The guide: commands"` || yamlScalar("Plain") != "Plain" {
		t.Errorf("yamlScalar = %q", got)
	}
}

// What people and agents read about sharing has the words of the apps:
// publish a public page, send a copy.
func TestSharingHasTheWordsOfTheApps(t *testing.T) {
	pages := referencePages()
	pages["the guide"] = Guide()
	for name, text := range pages {
		for _, old := range []string{"public link", "public cop", "frozen cop", "**Send to a person**"} {
			if i := strings.Index(strings.ToLower(text), strings.ToLower(old)); i >= 0 {
				t.Errorf("%s still says %q: …%s…", name, old, text[max(0, i-60):min(len(text), i+60)])
			}
		}
	}
	for page, want := range map[string]string{
		"docs/reference/agent-guide.md": "Publish a public page, or send a copy",
		"docs/reference/mcp-tools.md":   "Publish a public page on a share host, or send a copy to a person.",
	} {
		if !strings.Contains(pages[page], want) {
			t.Errorf("%s lacks %q", page, want)
		}
	}
}

// The page says how to read the guide on a computer that has the CLI. Only
// setup --print prints it: help is the list of commands.
func TestTheAgentGuidePageNamesTheCommandThatPrintsIt(t *testing.T) {
	intro, _, _ := strings.Cut(AgentGuideReference(), "Post work for your human.")
	if !strings.Contains(intro, "`cadenza setup --print`") || strings.Contains(intro, "`cadenza help`") {
		t.Errorf("intro: %s", intro)
	}
}
