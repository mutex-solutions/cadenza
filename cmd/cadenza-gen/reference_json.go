package main

import (
	"encoding/json"
	"reflect"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// referenceSchema is the version of reference.json's shape. Raise it when a
// field changes meaning or goes away; adding a field keeps it.
const referenceSchema = 1

// installerEnv are the variables install.sh reads, not the server or the CLI.
var installerEnv = []string{"CADENZA_VERSION", "CADENZA_INSTALL_DIR", "CADENZA_SKIP_CHECKSUM", "CADENZA_SKIP_SIGNATURE"}

// Reference is docs/reference/reference.json: everything a hand-written docs
// page may name, so the site's CI can check its pages against the code of a
// release.
type Reference struct {
	Schema      int               `json:"schema"`
	Commands    []refCommand      `json:"commands"`
	GlobalFlags []refFlag         `json:"global_flags"`
	CommonExits []refExit         `json:"common_exits"`
	MCPTools    []refTool         `json:"mcp_tools"`
	Endpoints   []refEndpoint     `json:"endpoints"`
	Env         refEnv            `json:"env"`
	ErrorKinds  []refKind         `json:"error_kinds"`
	Templates   []refTemplate     `json:"templates"`
	Blocks      []string          `json:"blocks"`
	Pages       map[string]string `json:"pages"`
}

type refCommand struct {
	Name    string    `json:"name"`
	Usage   string    `json:"usage"`
	Summary string    `json:"summary"`
	Agent   bool      `json:"agent"`
	Flags   []refFlag `json:"flags"`
	Exits   []refExit `json:"exits"`
}

type refFlag struct {
	Name      string `json:"name"`
	Value     bool   `json:"value"`
	RenamedTo string `json:"renamed_to,omitempty"`
}

type refExit struct {
	Code    int    `json:"code"`
	Meaning string `json:"meaning"`
}

type refTool struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	RemoteOnly  bool     `json:"remote_only"`
	Arguments   []refArg `json:"arguments"`
}

type refArg struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

type refEndpoint struct {
	Name    string `json:"name"`
	Method  string `json:"method"`
	Path    string `json:"path"`
	Auth    string `json:"auth"`
	Guard   string `json:"guard"`
	Role    string `json:"role,omitempty"`
	Agent   bool   `json:"agent"`
	Summary string `json:"summary"`
	Input   string `json:"input,omitempty"`
	Query   string `json:"query,omitempty"`
	Output  string `json:"output,omitempty"`
}

type refEnv struct {
	Server    []refServerVar `json:"server"`
	CLI       []refCLIVar    `json:"cli"`
	Installer []string       `json:"installer"`
}

type refServerVar struct {
	Words       []string `json:"words,omitempty"`
	Name        string   `json:"name"`
	Default     string   `json:"default"`
	Shown       string   `json:"shown_default,omitempty"`
	Mode        string   `json:"mode"`
	Group       string   `json:"group"`
	Description string   `json:"description"`
}

type refCLIVar struct {
	Words       []string `json:"words,omitempty"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
}

type refKind struct {
	Kind       string `json:"kind"`
	HTTPStatus int    `json:"http_status"`
	ExitCode   int    `json:"exit_code"`
	Meaning    string `json:"meaning"`
}

type refTemplate struct {
	Name   string    `json:"name"`
	UseFor string    `json:"use_for"`
	Review bool      `json:"review"`
	Asks   bool      `json:"asks"`
	Slots  []refSlot `json:"slots"`
}

type refSlot struct {
	Name     string `json:"name"`
	Block    string `json:"block"`
	Required bool   `json:"required"`
}

// ReferenceJSON renders docs/reference/reference.json.
func ReferenceJSON() string {
	r := Reference{Schema: referenceSchema, GlobalFlags: refFlags(spec.GlobalFlags), CommonExits: refExits(spec.CommonExits),
		Env: refEnv{Installer: installerEnv}, Pages: map[string]string{}}
	for _, c := range spec.Commands {
		r.Commands = append(r.Commands, refCommand{Name: c.Name, Usage: c.Usage, Summary: c.Summary(), Agent: c.Agent,
			Flags: refFlags(c.Flags), Exits: refExits(c.Exits)})
	}
	r.MCPTools = refTools()
	for _, e := range spec.Endpoints {
		r.Endpoints = append(r.Endpoints, refEndpoint{Name: e.Name, Method: e.Method, Path: e.Path, Auth: string(e.Auth),
			Guard: string(e.Guard), Role: e.Role, Agent: e.Agent, Summary: e.Summary, Input: goTypeName(e.Input), Query: goTypeName(e.Query),
			Output: goTypeName(e.Output)})
	}
	for _, v := range shownServerVars() {
		r.Env.Server = append(r.Env.Server, refServerVar{Words: v.Words(), Name: v.Name, Default: v.Default, Shown: v.Shown, Mode: v.Mode,
			Group: v.Group, Description: v.About})
	}
	for _, v := range shownCLIVars() {
		setting := refCLIVar{Name: v.Name, Description: v.About}
		if v.Name == "CADENZA_NO_GUIDE_REFRESH" {
			setting.Words = []string{"1"}
		}
		r.Env.CLI = append(r.Env.CLI, setting)
	}
	for _, k := range kernel.Kinds {
		r.ErrorKinds = append(r.ErrorKinds, refKind{Kind: string(k), HTTPStatus: httpapi.StatusOf(k), ExitCode: spec.ExitOf(k),
			Meaning: kindMeanings[k]})
	}
	for _, d := range template.Builtins() {
		t := refTemplate{Name: d.Name, UseFor: d.UseFor, Review: d.Review, Asks: d.Ask != nil, Slots: []refSlot{}}
		for _, s := range d.Slots {
			t.Slots = append(t.Slots, refSlot{Name: s.Name, Block: string(s.Block), Required: s.Required})
		}
		r.Templates = append(r.Templates, t)
	}
	for _, b := range template.Blocks() {
		r.Blocks = append(r.Blocks, string(b))
	}
	for path := range referencePages() {
		r.Pages[path[len("docs/reference/"):]] = "generated"
	}
	out, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		fail(err)
	}
	return string(out) + "\n"
}

func refFlags(fl []spec.Flag) []refFlag {
	out := []refFlag{}
	for _, f := range fl {
		out = append(out, refFlag{Name: f.Name, Value: f.Value, RenamedTo: f.RenamedTo})
	}
	return out
}

func refExits(codes []spec.ExitCode) []refExit {
	out := []refExit{}
	for _, c := range codes {
		out = append(out, refExit{Code: c.Code, Meaning: c.Meaning})
	}
	return out
}

// refTools lists the MCP tools as a client sees them, as MCPReference does.
func refTools() []refTool {
	tools, err := listTools()
	if err != nil {
		fail(err)
	}
	local := mcptools.ToolNames(false)
	var out []refTool
	for _, t := range tools {
		tool := refTool{Name: t.Name, Description: t.Description, RemoteOnly: !slices.Contains(local, t.Name), Arguments: []refArg{}}
		for _, row := range argumentRows(t.InputSchema) {
			tool.Arguments = append(tool.Arguments, refArg{Name: trimCode(row[0]), Type: row[1], Required: row[2] == "yes", Description: row[3]})
		}
		out = append(out, tool)
	}
	return out
}

// trimCode drops the backticks code() put around a name.
func trimCode(s string) string {
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' {
		return s[1 : len(s)-1]
	}
	return s
}

// goTypeName is the Go type name of a body, query or answer, or "".
func goTypeName(v any) string {
	if v == nil {
		return ""
	}
	return reflect.TypeOf(v).Name()
}
