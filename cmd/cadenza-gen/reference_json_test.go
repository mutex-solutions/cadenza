package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// reference.json names everything the site's pages may mention, so its CI
// can check them against a release.
func parsedReference(t *testing.T) Reference {
	t.Helper()
	var r Reference
	if err := json.Unmarshal([]byte(ReferenceJSON()), &r); err != nil {
		t.Fatal(err)
	}
	if r.Schema != referenceSchema {
		t.Errorf("schema %d", r.Schema)
	}
	return r
}

func TestReferenceJSONHasEveryCommand(t *testing.T) {
	r := parsedReference(t)
	for _, c := range spec.Commands {
		i := slices.IndexFunc(r.Commands, func(x refCommand) bool { return x.Name == c.Name })
		if i < 0 {
			t.Errorf("command %s is missing", c.Name)
		} else if len(r.Commands[i].Flags) != len(c.Flags) || len(r.Commands[i].Exits) != len(c.Exits) {
			t.Errorf("command %s: flags or exits differ", c.Name)
		}
	}
	if len(r.GlobalFlags) != len(spec.GlobalFlags) || len(r.CommonExits) != len(spec.CommonExits) {
		t.Error("global flags or common exit codes are missing")
	}
}

func TestReferenceJSONHasEveryToolAndArgument(t *testing.T) {
	r := parsedReference(t)
	var names []string
	for _, tool := range r.MCPTools {
		names = append(names, tool.Name)
		for _, a := range tool.Arguments {
			if strings.Contains(a.Name, "`") || a.Type == "" {
				t.Errorf("tool %s: argument %+v", tool.Name, a)
			}
		}
	}
	if !slices.Equal(names, mcptools.ToolNames(true)) {
		t.Errorf("tools %v", names)
	}
}

func TestReferenceJSONHasTheRest(t *testing.T) {
	r := parsedReference(t)
	if len(r.Endpoints) != len(spec.Endpoints) || len(r.Env.Server) != len(shownServerVars()) || len(r.Env.CLI) != len(shownCLIVars()) ||
		len(r.ErrorKinds) != len(kernel.Kinds) || len(r.Env.Installer) == 0 {
		t.Error("endpoints, variables or error kinds are missing")
	}
	for _, k := range r.ErrorKinds {
		if k.Meaning == "" || k.HTTPStatus == 0 {
			t.Errorf("error kind %s has no meaning or status", k.Kind)
		}
	}
	if r.Pages["cli.md"] != "generated" || r.Pages["agent-guide.md"] != "generated" {
		t.Errorf("pages %v", r.Pages)
	}
}

// Each generated page tells the site where it goes in the Reference group.
func TestReferencePagesHaveASidebarOrder(t *testing.T) {
	for path, body := range referencePages() {
		if sidebarOrder[path] == 0 {
			t.Errorf("%s has no sidebar order", path)
		}
		if !strings.Contains(body, "\nsidebar:\n  order: ") || !strings.HasPrefix(body, "---\ntitle: ") {
			t.Errorf("%s frontmatter:\n%.200s", path, body)
		}
	}
}

func TestReferenceNamesTheWordsForEachSwitch(t *testing.T) {
	var r struct {
		Env struct {
			Server, CLI []struct {
				Name  string
				Words []string
			}
		}
	}
	if err := json.Unmarshal([]byte(ReferenceJSON()), &r); err != nil {
		t.Fatal(err)
	}
	for _, v := range slices.Concat(r.Env.Server, r.Env.CLI) {
		var want []string
		switch v.Name {
		case "CADENZA_HOME_PASSWORD", "CADENZA_WEB_SOURCES", "CADENZA_DISCOVERY", "CADENZA_FAIR_USE", "CADENZA_HOSTED":
			want = strings.Fields("on true yes 1 off false no 0")
		case "CADENZA_NO_GUIDE_REFRESH", "CADENZA_AUTO_SECRET_KEY", "CADENZA_EXPO", "CADENZA_S3_CORS", "CADENZA_SHARE_HOSTS_LOOPBACK", "CADENZA_SSO_ALLOW_HTTP", "CADENZA_SSO_ALLOW_LOOPBACK":
			want = []string{"1"}
		case "CADENZA_UPDATE_CHECK":
			want = strings.Fields("on off log")
		default:
			continue
		}
		if !slices.Equal(v.Words, want) {
			t.Errorf("%s words: %v, want %v", v.Name, v.Words, want)
		}
	}
}
