package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// reference.json names everything the site's pages may mention, so its CI
// can check them against a release.
func TestReferenceJSONCoversTheCode(t *testing.T) {
	var r Reference
	if err := json.Unmarshal([]byte(ReferenceJSON()), &r); err != nil {
		t.Fatal(err)
	}
	if r.Schema != referenceSchema {
		t.Errorf("schema %d", r.Schema)
	}
	names := func(n int, name func(int) string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = name(i)
		}
		return out
	}
	for _, c := range spec.Commands {
		i := slices.IndexFunc(r.Commands, func(x refCommand) bool { return x.Name == c.Name })
		if i < 0 {
			t.Errorf("command %s is missing", c.Name)
			continue
		}
		if len(r.Commands[i].Flags) != len(c.Flags) || len(r.Commands[i].Exits) != len(c.Exits) {
			t.Errorf("command %s: flags or exits differ", c.Name)
		}
	}
	tools := names(len(r.MCPTools), func(i int) string { return r.MCPTools[i].Name })
	if !slices.Equal(tools, mcptools.ToolNames(true)) {
		t.Errorf("tools %v", tools)
	}
	if len(r.Endpoints) != len(spec.Endpoints) || len(r.Env.Server) != len(app.EnvVars) || len(r.Env.CLI) != len(spec.CLIEnv) ||
		len(r.ErrorKinds) != len(kernel.Kinds) || len(r.GlobalFlags) != len(spec.GlobalFlags) {
		t.Error("endpoints, variables, error kinds or global flags are missing")
	}
	for _, k := range r.ErrorKinds {
		if k.Meaning == "" || k.HTTPStatus == 0 {
			t.Errorf("error kind %s has no meaning or status", k.Kind)
		}
	}
	for _, tool := range r.MCPTools {
		for _, a := range tool.Arguments {
			if strings.Contains(a.Name, "`") || a.Type == "" {
				t.Errorf("tool %s: argument %+v", tool.Name, a)
			}
		}
	}
	if r.Pages["cli.md"] != "generated" || r.Pages["agent-guide.md"] != "generated" {
		t.Errorf("pages %v", r.Pages)
	}
}

// Each generated page tells the site where it goes in the Reference group.
func TestReferencePagesHaveASidebarOrder(t *testing.T) {
	for path, body := range referencePages() {
		order := sidebarOrder[path]
		if order == 0 {
			t.Errorf("%s has no sidebar order", path)
			continue
		}
		if !strings.Contains(body, "\nsidebar:\n  order: ") || !strings.HasPrefix(body, "---\ntitle: ") {
			t.Errorf("%s frontmatter:\n%.200s", path, body)
		}
	}
}
