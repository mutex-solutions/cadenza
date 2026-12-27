package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// keysFile is the one generated file about keys for agents.
const keysFile = "client/packages/app-transport/src/api.keys.gen.ts"

// withVars runs do with these lists of variables in place of the real ones.
func withVars(server []app.EnvVar, cli []spec.EnvVar, do func()) {
	wasServer, wasCLI := app.EnvVars, spec.CLIEnv
	defer func() { app.EnvVars, spec.CLIEnv = wasServer, wasCLI }()
	app.EnvVars, spec.CLIEnv = server, cli
	do()
}

// Everything generated is, byte for byte, what it would be without the hidden
// switches; showing one would change it.
func TestHiddenSwitchesChangeNothingGenerated(t *testing.T) {
	shownServer := slices.DeleteFunc(slices.Clone(app.EnvVars), func(v app.EnvVar) bool { return v.Hidden })
	shownCLI := slices.DeleteFunc(slices.Clone(spec.CLIEnv), func(v spec.EnvVar) bool { return v.Hidden })
	if len(shownServer) == len(app.EnvVars) || len(shownCLI) == len(spec.CLIEnv) {
		t.Fatal("no hidden variable to try this with")
	}
	got := generated()
	var without, shown map[string]string
	withVars(shownServer, shownCLI, func() { without = generated() })
	for path, body := range without {
		if got[path] != body {
			t.Errorf("%s differs from one without the hidden variables", path)
		}
	}
	server, cli := slices.Clone(app.EnvVars), slices.Clone(spec.CLIEnv)
	for i := range server {
		server[i].Hidden = false
	}
	for i := range cli {
		cli[i].Hidden = false
	}
	withVars(server, cli, func() { shown = generated() })
	for _, path := range []string{"docs/reference/configuration.md", "docs/reference/reference.json"} {
		if shown[path] == without[path] {
			t.Errorf("%s doesn't change when the variables are shown: this test proves nothing", path)
		}
	}
}

// No reference, guide or tool list names a call, a guard or a switch for keys.
func TestNothingGeneratedNamesKeysForAgents(t *testing.T) {
	words := []string{"CADENZA_AGENT_KEYS", spec.FeatureAgentKeys, string(spec.GuardKeyMachine), string(spec.GuardKeyHelper)}
	for _, e := range spec.KeyEndpoints {
		words = append(words, "`"+e.Name+"`", `"`+e.Name+`"`, e.Path)
		if _, listed := spec.Lookup(e.Name); listed {
			t.Errorf("%s is among the ordinary calls", e.Name)
		}
		for _, remote := range []bool{false, true} {
			if slices.Contains(mcptools.ToolNames(remote), e.Name) {
				t.Errorf("%s is an MCP tool", e.Name)
			}
		}
	}
	for path, body := range generated() {
		if path == keysFile {
			continue
		}
		for _, w := range words {
			if strings.Contains(body, w) {
				t.Errorf("%s names %s", path, w)
			}
		}
	}
}

// The apps' types about keys: what the owner's calls send and answer, and
// nothing only an agent or a helper sends.
func TestKeyTypesAreTheOwners(t *testing.T) {
	ts := generated()[keysFile]
	for _, want := range []string{
		`export type Admin = "no" | "unknown" | "yes";`,
		"  round: number;\n  warned: Admin;\n",
		"  mine: boolean;\n  last_report_missing: boolean;\n",
		"export interface Approve {\n  helper: string;\n  round: number;\n  warn: Admin;\n  unblock?: boolean;\n}",
		"export interface Answer {\n  sealed: string;\n  seen_warn: Admin;\n}",
	} {
		if !strings.Contains(ts, want) {
			t.Errorf("api.keys.gen.ts lacks %q", want)
		}
	}
	for _, other := range []string{"interface Post", "interface Context", "interface Error"} {
		if strings.Contains(ts, other) {
			t.Errorf("api.keys.gen.ts has %s", other)
		}
	}
}
